"""Offline participant UI checks against the packaged app. Never contacts TzKT or a wallet."""
from contextlib import contextmanager
from datetime import datetime, timezone
from http.client import HTTPConnection
import json
import os
from pathlib import Path
import re
import subprocess
import sys
import tempfile
import time

from playwright.sync_api import expect, sync_playwright


BAKER = "tz1burnburnburnburnburnburnburjAYjjX"
DELEGATE = "tz1SVyBKjhMcQAnQFcsN6pbvwouUVbKdFGFc"
STAKER = "tz1ZP8kRWHvF8FheSsLUVJgxc8PJZaEAbde6"
BOTH = "tz1eLjmgqoqEmw9i6eVV6a7ZqRPZwQrd9CzV"
LEFT = "tz1PNv89mrNEwFfiUC2kfBNPqw3UmsgstcEX"
DAY, XTZ = 86_400, 1_000_000
LEVEL = 6_359_900
CYCLE, POSITION = divmod(LEVEL - 1, 8192)


def profile_dir(home):
    root = Path(home, "Library", "Application Support") if sys.platform == "darwin" else Path(home)
    return root / "TezosBaker"


@contextmanager
def controller(home):
    env = dict(PATH=os.defpath, HOME=home, XDG_CONFIG_HOME=home, TMPDIR=home, LC_ALL="en",
               HTTP_PROXY="http://127.0.0.1:0", HTTPS_PROXY="http://127.0.0.1:0")
    session = profile_dir(home) / "session.json"
    proc = subprocess.Popen([str(Path(sys.argv[1]).resolve()), "--background"], env=env, cwd=home)
    try:
        deadline = time.monotonic() + 15
        while not session.exists():
            if proc.poll() is not None or time.monotonic() > deadline:
                raise RuntimeError("Controller did not start")
            time.sleep(0.03)
        data = json.loads(session.read_text())
        yield f"http://127.0.0.1:{data['Port']}", data["Token"]
    finally:
        proc.terminate()
        try:
            proc.wait(timeout=10)
        except subprocess.TimeoutExpired:
            proc.kill()
            proc.wait()
            raise


def ledger(now):
    # Перевод двум получателям. В карточку попадает только доля выбранного адреса.
    batch = dict(ID="b"*64, Cycle=CYCLE-2, FeeBPS=525, Created=now-2*DAY, Status="paid",
                 Total="22345678", Hash="oneDGhZacw99EEFaYDTtWfz5QEhUW3PPVFsHa7GShnLPuDn7gSd",
                 Lines=[dict(Address=DELEGATE, Amount="12345678"), dict(Address=BOTH, Amount="10000000")])
    return dict(Enabled=True, Minimum="1000000", Start=CYCLE-10, Busy=False, Ready=True,
                Problem="", Cycles=[], Due=[dict(Address=DELEGATE, Amount=2_750_000, Manual=False)],
                Next=None, Pending=None, Batches=[batch])


def directory(network, now, days):
    # Нулевой день — снимок без участников. Первый непустой снимок ещё не даёт динамики.
    people = [(DELEGATE, "delegate", 100), (STAKER, "staker", 120), (BOTH, "both", 12)]
    if not days:
        people = []
    elif days > 1:
        people.append((LEFT, "delegate", 50))
    rows = {address: dict(Address=address, Joined=now-age*DAY, Role=role, Balances=[])
            for address, role, age in people}
    samples = []
    for age in reversed(range(max(1, days))):
        balances = {
            DELEGATE: (12500 - age*53 + age % 4 * 120, 0),
            STAKER: (0, 8600 - age*15),
            BOTH: (4300, 1800) if age <= 12 else (0, 0),
            LEFT: (1400, 0) if 5 <= age <= 50 else (0, 0),
        }
        sample = dict(time=now-age*DAY, count=0, delegated=0, staked=0)
        for address, row in rows.items():
            delegated, staked = balances[address]
            row.update(Delegated=delegated*XTZ, Staked=staked*XTZ)
            if delegated or staked:
                row["Seen"] = sample["time"]
            row["Balances"].append((delegated+staked)*XTZ)
            sample["count"] += int(bool(delegated+staked))
            sample["delegated"] += delegated*XTZ
            sample["staked"] += staked*XTZ
        samples.append(sample)
    return dict(Network=network, Baker=BAKER, Revision=f"{days+1:064x}", Level=LEVEL,
                Samples=samples, Rows=[rows[a] for a in sorted(rows)], Payouts=ledger(now))


@contextmanager
def local_api(home):
    # Прямое обращение к loopback, без прокси, браузера и подмены ответов.
    with controller(home) as (origin, token):
        port = int(origin.rsplit(":", 1)[1])

        def call(path="state", cmd=None, value="", *, auth=True, expected=200):
            headers = {"Authorization": "Bearer " + token} if auth else {}
            body = None
            if cmd:
                body = json.dumps(dict(Cmd=cmd, Value=value))
                headers["Content-Type"] = "application/json"
                path = "action"
            conn = HTTPConnection("127.0.0.1", port, timeout=5)
            try:
                conn.request("POST" if cmd else "GET", "/api/" + path, body=body, headers=headers)
                response = conn.getresponse()
                assert response.status == expected, (path, cmd, response.status, expected)
                if expected == 200:
                    return json.loads(response.read())
            finally:
                conn.close()

        yield call


def wait_status(call, target):
    end = time.monotonic() + 6
    while True:
        state = call()
        assert state["NetworkName"] == "shadownet" and state["Config"]["Address"] == BAKER
        assert not state["Node"]["Synced"] and state["Baker"] == state["DAL"] == "off"
        status = state["Delegators"]
        assert not status["CanRefresh"] and "Rows" not in status and "Samples" not in status
        if status["Status"] == target and not status["Busy"]:
            return status
        assert time.monotonic() < end, (target, status["Status"])
        time.sleep(0.05)


def check_controller(home):
    scope = f"shadownet:{BAKER}"
    with local_api(home) as call:
        call(cmd="language", value="en")
        call(cmd="address", value=BAKER)
        assert not wait_status(call, "off")["Enabled"]
        assert call("delegators") is None
        call(cmd="delegators", value=f"on:mainnet:{BAKER}", expected=409)
        call(cmd="delegators", value=f"on:shadownet:{STAKER}", expected=409)
        assert not call()["Delegators"]["Enabled"]
        call(cmd="delegators", value="on:" + scope)
        waiting = wait_status(call, "waiting")
        assert waiting["Enabled"] and not waiting["Revision"]
        call(cmd="delegators", value="refresh:" + scope, expected=409)
        assert call("delegators") is None

    # Снимок помещаем в профиль только после штатной остановки контроллера.
    root = profile_dir(home)
    assert not (root / "session.json").exists()
    history = directory("shadownet", int(time.time()), 61)
    del history["Revision"], history["Payouts"]
    path = root / f"participants-{scope.replace(':', '-')}.json"
    with os.fdopen(os.open(path, os.O_CREAT | os.O_EXCL | os.O_WRONLY, 0o600), "w") as stream:
        json.dump(history, stream)
    assert path.stat().st_mode & 0o777 == 0o600

    with local_api(home) as call:
        ready = wait_status(call, "ready")
        assert ready["Enabled"] and ready["Revision"]
        call("delegators", auth=False, expected=403)
        result = call("delegators")
        assert result == dict(history, Revision=ready["Revision"])
        call(cmd="delegators", value="off:" + scope)
        disabled = wait_status(call, "off")
        assert not disabled["Enabled"] and not disabled["Revision"]
        assert call("delegators") is None
    with local_api(home) as call:
        assert not wait_status(call, "off")["Enabled"]
        assert call("delegators") is None
    print("Controller consent scope, cached directory, token check and revocation after restart OK")


def layout(page, lang, name, panel):
    expect(panel).to_be_visible()
    for width, height in ((390, 844), (1024, 704), (1440, 1092)):
        page.set_viewport_size({"width": width, "height": height})
        page.locator("main, .app").evaluate_all("els => els.forEach(e => e.scrollTop = 0)")
        for box in (page.locator("body"), page.locator("main"), panel):
            assert box.evaluate("e => e.scrollWidth <= e.clientWidth + 1"), (lang, width, name, box)
        body = page.locator("body").inner_text()
        assert all(x not in body for x in ("NaN", "undefined", "Infinity", "Invalid Date")), body
    if lang in ("ru", "en") and (folder := os.getenv("BAKER_SHOTS")):
        Path(folder).mkdir(parents=True, exist_ok=True)
        page.mouse.move(1, 1)
        page.screenshot(path=Path(folder, f"{lang}-delegators-{name}.png"), animations="disabled")


def check(browser, origin, state, lang):
    mainnet = lang in ("en", "ja")
    network = "mainnet" if mainnet else "shadownet"
    chain = "NetXdQprcVkpaWU" if mainnet else "NetXsqzbfFenSTS"
    theme = "light" if mainnet else "dark"
    now = int(time.time())
    head = datetime.now(timezone.utc).isoformat()
    state["Config"].update(Network=network, Wizard="dashboard", Address=BAKER, Theme=theme, PayoutFee="5.25")
    state["Node"].update(ChainID=chain, Synced=True, HeadTime=head, Level=LEVEL)
    state.update(NetworkName=network, NetworkID=chain, Language=lang, LanguageRequired=False,
                 Task="node", Phase="ready", Version="26.1", Baker="off", PendingAction="")
    policy = dict(Limit=2_000_000, Edge=100_000_000, MaxLimit=9_000_000, Delay=5, Pending=[],
                  Own="6000000000", External="10400000000", Delegated="16800000000",
                  Stakers=2, Delegators=3)
    state["Report"] = dict(address=BAKER, consensus=BAKER, delegate="active", ready=True,
                           pending="", pendingCount=0, pendingCycle=0, forbidden=False, level=LEVEL,
                           cycle=CYCLE, cyclePosition=POSITION, blocksPerCycle=8192, blockDelay=6,
                           headTime=head, balance="3329.99", staked="6000", power="7109.99",
                           minimumStake="600", minimumPower="6000", missed=0, dalAttested=42,
                           dalAttestable=42, evidenceLevel=LEVEL-3, nextKind="none", policy=policy)
    state["Delegators"] = status = dict(Enabled=False, Status="off", Busy=False,
                                        CanRefresh=False, Revision="")
    data = {}
    errors, commands, requests = [], [], []
    static = {origin + path for path in ("/", "/main.css", "/main.js", "/logo.svg", "/favicon.ico")}

    def publish(days):
        data.update(directory(network, now, days))
        status.update(Enabled=True, Status="ready", CanRefresh=True, Revision=data["Revision"])

    # Из контроллера читаем только статику. Все команды и данные изолированы в этом профиле.
    def route(r):
        req = r.request
        if req.url == origin + "/api/action" and req.method == "POST":
            body = req.post_data_json
            commands.append(body)
            if body["Cmd"] == "delegators":
                action = body["Value"].split(":")[0]
                if action == "on":
                    publish(0)
                elif action == "refresh":
                    publish(1)
                elif action == "off":
                    status.update(Enabled=False, Status="off", CanRefresh=False, Revision="")
        elif req.url.split("?")[0] == origin + "/api/delegators" and req.method == "GET":
            if not status["Enabled"]:
                errors.append("Directory requested without consent")
                return r.abort()
            requests.append(data["Revision"])
            return r.fulfill(json=data)
        elif req.url != origin + "/api/state" or req.method != "GET":
            if req.method == "GET" and req.url in static:
                return r.continue_()
            errors.append("Unexpected request")
            return r.abort()
        view = state.copy()
        if req.headers.get("x-payouts") == "1":
            view["Payouts"] = ledger(now)
        else:
            view.pop("Payouts", None)
        r.fulfill(json=view)

    page = browser.new_page(viewport={"width": 1280, "height": 850}, service_workers="block")
    page.set_default_timeout(6000)
    page.on("pageerror", lambda exc: errors.append(str(exc)))
    page.context.route("**/*", route)
    page.goto(origin)
    expect(page.locator("html")).to_have_attribute("lang", lang)
    expect(page.locator("html")).to_have_attribute("data-theme", theme)

    def get(name):
        return page.get_by_test_id("delegators-" + name)

    def send(name, cmd, value):
        assert not commands, commands
        with page.expect_response(origin + "/api/action"):
            get(name).click()
        assert commands == [dict(Cmd=cmd, Value=value)], (lang, commands)
        commands.clear()

    def members(*addresses):
        rows = get("row")
        expect(rows).to_have_count(len(addresses))
        assert set(rows.evaluate_all("rs => rs.map(r => r.dataset.address)")) == set(addresses)

    def refresh():
        with page.expect_response(origin + "/api/state"):
            page.evaluate("window.dispatchEvent(new Event('focus'))")

    profile = f"{network}:{BAKER}"
    get("nav").click()
    expect(get("enable")).to_be_visible()
    expect(page.locator("main")).to_contain_text("TzKT")
    title = page.locator("main h1").inner_text()
    members()
    assert not requests
    with page.expect_response(lambda r: r.url.split("?")[0] == origin + "/api/delegators"):
        send("enable", "delegators", "on:" + profile)
    members()
    assert requests == [data["Revision"]]
    send("refresh", "delegators", "refresh:" + profile)
    members(DELEGATE, STAKER, BOTH)
    expect(page.locator("main").get_by_role("slider")).to_have_count(0)
    layout(page, lang, "first", get("table"))

    # Тот же адрес совмещает роли. В списке всех участников он встречается один раз.
    publish(61)
    refresh()
    slider = page.locator("main").get_by_role("slider")
    expect(slider).to_be_visible()
    members(DELEGATE, STAKER, BOTH)
    get("tab-delegate").click()
    members(DELEGATE, BOTH)
    get("tab-staker").click()
    members(STAKER, BOTH)
    get("tab-lefts").click()
    members(LEFT)
    get("tab-all").click()
    members(DELEGATE, STAKER, BOTH)
    for days in (60, 7, 30):
        period = page.locator("main .time button").filter(has_text=re.compile(rf"^{days}\s"))
        period.click()
        expect(period).to_have_attribute("aria-pressed", "true")
        slider.press("Home")
        expect(slider).to_have_attribute("aria-valuenow", "0")
        slider.press("End")
        expect(slider).to_have_attribute("aria-valuenow", str(days))
    layout(page, lang, "history", get("table"))
    send("csv", "delegatorsCSV", f"{profile}:{data['Revision']}:30")
    search = get("search")
    search.fill(DELEGATE[:8]+"…"+DELEGATE[-5:])
    members(DELEGATE)
    search.fill(BAKER)
    members()
    search.fill("")
    members(DELEGATE, STAKER, BOTH)
    get("filters").click()
    get("filter-min").fill("7000")
    get("filter-apply").click()
    members(DELEGATE, STAKER)
    get("filters").click()
    get("filter-due").check()
    get("filter-apply").click()
    members(DELEGATE)
    get("row").click()
    expect(get("profile")).to_be_visible()
    expect(get("profile")).to_contain_text(DELEGATE)
    expect(get("payout-history")).to_contain_text(re.compile(r"12[.,]345678"))
    expect(get("payout-history")).not_to_contain_text(re.compile(r"22[.,]345678"))
    layout(page, lang, "profile", get("profile"))
    page.keyboard.press("Escape")
    expect(get("profile")).to_be_hidden()
    get("row").click()
    get("profile").get_by_test_id("delegators-to-payouts").click()
    expect(page.get_by_test_id("payouts")).to_be_visible()
    get("nav").click()
    expect(get("table")).to_be_visible()
    send("disable", "delegators", "off:" + profile)
    expect(get("enable")).to_be_visible()
    members()
    assert not errors and not commands, (lang, errors, commands)
    page.close()
    print(lang, network, "Delegators consent, snapshots, roles, filters, payment history and CSV OK")
    return title


if __name__ == "__main__":
    with tempfile.TemporaryDirectory() as home:
        check_controller(home)
    with tempfile.TemporaryDirectory() as home, sync_playwright() as pw, controller(home) as (origin, token):
        initial = pw.request.new_context().get(origin + "/api/state", max_redirects=0,
                                              headers={"Authorization": "Bearer " + token})
        assert initial.status == 200 and initial.json()["Delegators"]["Status"] == "off"
        browser = pw.chromium.launch(executable_path=os.getenv("CHROMIUM_BIN"))
        try:
            titles = {check(browser, origin, initial.json(), lang) for lang in ("ru", "en", "es", "fr", "ja")}
            assert len(titles) == 5 and all(titles), titles
        finally:
            browser.close()
