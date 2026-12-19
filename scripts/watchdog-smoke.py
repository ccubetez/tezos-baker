"""Packaged Watchdog UI, offline. Only static assets reach the server."""
from datetime import datetime, timezone
import json
import os
from pathlib import Path
import subprocess
import sys
import tempfile
import time

from playwright.sync_api import expect, sync_playwright


ADDRESS = "tz1KuxKxPSnwLiTqZ37LRw6AXUt553ouPvEY"
KEY = "tz1PNv89mrNEwFfiUC2kfBNPqw3UmsgstcEX"
BOT = "1234567890:" + "x" * 35  # Синтетическая строка. Telegram не вызывается.
CHAT = "-1001234567890"


def check(browser, origin, state, lang):
    mainnet = lang in ("en", "ja")
    network = "mainnet" if mainnet else "shadownet"
    chain = "NetXdQprcVkpaWU" if mainnet else "NetXsqzbfFenSTS"
    now, level = int(time.time()), 6359900
    head = datetime.now(timezone.utc).isoformat()
    state["Config"].update(Network=network, Wizard="dashboard", WatchOnly=False, Consent=True,
                           Address=ADDRESS, Policy="ac", Theme="light" if mainnet else "dark")
    state["Node"].update(ChainID=chain, Synced=True, HeadTime=head, Level=level, Peers=32,
                         Protocol="PtUSHuaiA2pg9vB3Lruk6qkuvu55J41qxECxUuNRXj3HDFmykQy")
    state["LocalKey"].update(State="ready", Address=KEY,
                             PublicKey="edpktfYsKU8VnfSYBFmLa99mxsLtjwZsmv52KsQn4tscpyYxJWA91m")
    state["Dashboard"].update(Updated=now, Started=now-3600, Vote="pass")
    state["Unlock"].update(Mode="auto", Automatic=True, Saved=True)
    state["Machine"].update(Memory=16 << 30, Disk=150 << 30)
    state.update(NetworkName=network, NetworkID=chain, Language=lang, LanguageRequired=False,
                 LocalNode=True, LocalServices=True, Fresh=False, Task="node", Phase="ready", Version="26.0",
                 Baker="running", BakerStartLevel=level-500, DAL="ready", DALPeers=9, Signer="ready",
                 ManagedSigner="ready", Protection="active", Battery=dict(Source="ac", Percent=100))
    state["Report"] = dict(address=ADDRESS, consensus=KEY, companion="", delegate="active", ready=True,
                           pending="", pendingCount=0, pendingCycle=0, forbidden=False, level=level,
                           cycle=776, cyclePosition=2900, blocksPerCycle=8192, blockDelay=6,
                           headTime=head, balance="3329.99", staked="6000", power="7109.99",
                           minimumStake="600", minimumPower="6000", missed=0, dalAttested=42,
                           dalAttestable=42, evidenceLevel=level-3, nextKind="none")
    state["LaunchNonce"] = "initial-attempt"
    state["Watchdog"] = w = dict(Enabled=True, Recovery=False, Armed=False, CanArm=False,
                                 Status="healthy", Reason="", Attempts=0, Next=0, Since=now-300,
                                 Vote="pass", History=[dict(At=now-300, Code="enabled")])
    state["Telegram"] = tg = dict(Available=True, Enabled=False, Saved=False, Busy=False,
                                  Error="", Status="", LastSent=0)
    commands, errors = [], []

    def route(r):
        req = r.request
        if req.url == origin + "/api/action" and req.method == "POST":
            data = req.post_data_json
            cmd, value = data["Cmd"], data["Value"]
            commands.append((cmd, value))
            if cmd == "watchdog":
                enabled = value == network + ":on"
                w.update(Enabled=enabled, Status="healthy" if enabled else "off")
            elif cmd == "watchRecovery":
                w.update(Recovery=value == network + ":on", CanArm=value == network + ":on")
            elif cmd == "watchArm":
                armed = value != network + ":off"
                w.update(Armed=armed, CanArm=not armed)
                state["LaunchNonce"] = "after-confirmation"
            elif cmd == "telegramSet":
                tg.update(Busy=True, Status="saving")
            elif cmd == "telegramToggle":
                tg.update(Enabled=value == network + ":on", Status="")
            elif cmd == "telegramTest":
                tg.update(Status="", Error="rejected")
            elif cmd == "telegramForget":
                tg.update(Saved=False, Enabled=False, Error="", Status="", LastSent=0)
        elif req.url != origin + "/api/state" or req.method != "GET":
            if req.method == "GET" and req.url in static:
                return r.continue_()
            errors.append("Unexpected request")
            return r.abort()
        r.fulfill(json=state)

    static = {origin + path for path in ("/", "/main.css", "/main.js", "/logo.svg", "/favicon.ico")}
    page = browser.new_page(viewport={"width": 1280, "height": 850}, service_workers="block")
    page.set_default_timeout(5000)
    page.on("pageerror", lambda e: errors.append(str(e)))
    page.route("**/*", route)
    page.goto(origin)
    expect(page.locator("html")).to_have_attribute("lang", lang)
    get = page.get_by_test_id
    panel = get("watch-panel")

    def send(name, cmd, value):
        assert not commands
        with page.expect_response(origin + "/api/action"):
            get(name).click()
        assert commands == [(cmd, value)], (lang, name)
        commands.clear()

    def refresh():
        with page.expect_response(origin + "/api/state"):
            page.evaluate("window.dispatchEvent(new Event('focus'))")

    def layout():
        for width, height in ((1024, 704), (1280, 850)):
            page.set_viewport_size({"width": width, "height": height})
            page.locator("main").evaluate("e => e.scrollTop = 0")
            for box in (page.locator("main"), panel):
                assert box.evaluate("e => e.scrollWidth <= e.clientWidth+1"), (lang, width)
            assert all(x not in panel.inner_text() for x in ("NaN", "undefined", "Infinity"))
            if directory := os.getenv("BAKER_SHOTS"):
                Path(directory).mkdir(parents=True, exist_ok=True)
                page.screenshot(path=Path(directory, f"{lang}-watchdog-{width}.png"), animations="disabled")

    get("watch-banner").click()
    expect(panel).to_be_visible()
    expect(get("watch-health")).to_be_visible()
    label = get("watch-toggle").get_attribute("aria-label")
    expect(get("watch-toggle")).to_be_checked()
    send("watch-toggle", "watchdog", network + ":off")
    expect(get("watch-toggle")).not_to_be_checked()
    expect(get("watch-recover")).to_be_disabled()
    send("watch-toggle", "watchdog", network + ":on")
    expect(get("watch-recover")).not_to_be_checked()
    send("watch-recover", "watchRecovery", network + ":on")

    # Смена сеанса аннулирует предыдущее согласие.
    expect(get("watch-arm")).to_be_disabled()
    get("watch-consent").check()
    if mainnet:
        expect(get("watch-arm")).to_be_disabled()
        get("watch-mainnet").check()
    else:
        expect(get("watch-mainnet")).to_have_count(0)
    expect(get("watch-arm")).to_be_enabled()
    state["LaunchNonce"] = "new-attempt"
    refresh()
    expect(get("watch-consent")).not_to_be_checked()
    expect(get("watch-arm")).to_be_disabled()
    get("watch-consent").check()
    if mainnet:
        expect(get("watch-mainnet")).not_to_be_checked()
        expect(get("watch-arm")).to_be_disabled()
        get("watch-mainnet").check()
    approval = "watch-confirmed-mainnet" if mainnet else "watch-confirmed"
    send("watch-arm", "watchArm", f"{approval}:{chain}:{ADDRESS}:{KEY}:pass:{network}:new-attempt")
    expect(get("watch-consent")).to_have_count(0)
    healthy = get("watch-health").inner_text()
    w.update(Status="retry", Reason="dal", Next=now+120, Attempts=1, Since=now-30,
             History=[dict(At=now-45, Code="armed"), dict(At=now-30, Code="dal")])
    refresh()
    expect(get("watch-health")).not_to_have_text(healthy)
    expect(get("watch-countdown")).to_be_visible()
    expect(get("watch-history")).to_contain_text("DAL")
    w.update(Status="healthy", Reason="", Attempts=0, Next=0, Since=now)
    w["History"].append(dict(At=now, Code="recovered"))
    refresh()
    expect(get("watch-countdown")).to_have_count(0)

    # Подключение только после явного согласия, отправка из браузера исключена.
    get("tg-setup").click()
    expect(get("tg-token")).to_have_attribute("type", "password")
    expect(get("tg-token")).to_have_attribute("autocomplete", "new-password")
    get("tg-token").fill(BOT)
    get("tg-chat").fill(CHAT)
    expect(get("tg-save")).to_be_disabled()
    get("tg-confirm").check()
    get("tg-chat").fill("4503599627370496")
    expect(get("tg-save")).to_be_disabled()
    expect(get("tg-confirm")).to_be_disabled()
    get("tg-chat").fill(CHAT)
    get("tg-token").fill("123:invalid")
    expect(get("tg-save")).to_be_disabled()
    expect(get("tg-confirm")).to_be_disabled()
    get("tg-token").fill(BOT)
    expect(get("tg-confirm")).not_to_be_checked()
    get("tg-confirm").check()
    send("tg-save", "telegramSet", json.dumps(dict(Network=network, Token=BOT, ChatID=CHAT),
                                               separators=(",", ":")))
    # До ответа хранилища поля уже очищены и вторая отправка невозможна.
    expect(get("tg-save")).to_be_disabled()
    assert page.evaluate("""secrets => [document.body.innerText, location.href, JSON.stringify(localStorage),
        JSON.stringify(sessionStorage), ...Array.from(document.querySelectorAll('input'), e => e.value)]
        .every(s => secrets.every(value => !s.includes(value)))""", [BOT, CHAT])
    tg.update(Busy=False, Enabled=True, Saved=True, Status="tested", LastSent=now)
    refresh()
    expect(get("tg-toggle")).to_be_checked()
    layout()
    send("tg-toggle", "telegramToggle", network + ":off")
    expect(get("tg-toggle")).not_to_be_checked()
    send("tg-toggle", "telegramToggle", network + ":on")
    expect(get("tg-toggle")).to_be_checked()
    send("tg-test", "telegramTest", network)
    expect(get("tg-status")).to_contain_text("/start")
    send("tg-disconnect", "telegramForget", network)
    expect(get("tg-setup")).to_be_visible()
    send("watch-arm", "watchArm", network + ":off")
    expect(get("watch-consent")).not_to_be_checked()
    send("watch-recover", "watchRecovery", network + ":off")
    expect(get("watch-recover")).not_to_be_checked()
    state["Config"]["WatchOnly"] = True
    w.update(Recovery=False, CanArm=False)
    refresh()
    expect(get("watch-recover")).to_be_disabled()
    expect(panel.locator('[data-testid="watch-arm"]:enabled')).to_have_count(0)
    assert not commands and not errors, (lang, errors)
    page.close()
    print(lang, network, "Watchdog recovery, session scope and Telegram controls OK")
    return label


with tempfile.TemporaryDirectory() as home, sync_playwright() as pw:
    env = dict(PATH=os.defpath, HOME=home, XDG_CONFIG_HOME=home, LC_ALL="en", TMPDIR=home,
               HTTP_PROXY="http://127.0.0.1:0", HTTPS_PROXY="http://127.0.0.1:0")
    browser = pw.chromium.launch(executable_path=os.getenv("CHROMIUM_BIN"))
    proc = subprocess.Popen([str(Path(sys.argv[1]).resolve()), "--background"], env=env, cwd=home)
    try:
        config = Path(home, "Library", "Application Support") if sys.platform == "darwin" else Path(home)
        session = config / "TezosBaker" / "session.json"
        deadline = time.monotonic() + 10
        while not session.exists():
            if proc.poll() is not None or time.monotonic() > deadline:
                raise RuntimeError("Controller did not start")
            time.sleep(0.03)
        data = json.loads(session.read_text())
        origin = f"http://127.0.0.1:{data['Port']}"
        initial = pw.request.new_context().get(
            origin + "/api/state", max_redirects=0,
            headers={"Authorization": "Bearer " + data["Token"]})
        assert initial.status == 200
        assert not initial.json()["Watchdog"]["Armed"]
        assert not initial.json()["Telegram"]["Enabled"]
        labels = {check(browser, origin, initial.json(), lang) for lang in ("ru", "en", "es", "ja", "fr")}
        assert len(labels) == 5 and all(labels), labels
    finally:
        proc.terminate()
        proc.wait(timeout=10)
        browser.close()
