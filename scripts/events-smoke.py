"""Packaged Events UI and local preferences. No real notifications or network traffic."""
from datetime import datetime, timedelta, timezone
import json
import os
from pathlib import Path
import runpy
import tempfile
import time

from playwright.sync_api import expect, sync_playwright


harness = runpy.run_path(str(Path(__file__).with_name("delegators-smoke.py")))
BAKER, KEY = harness["BAKER"], harness["DELEGATE"]
LEVEL, CYCLE, POSITION = harness["LEVEL"], harness["CYCLE"], harness["POSITION"]
# Исторический переход, для которого клиент знает совместимые версии Octez.
PROTOCOL = "PsUshuai9QapM5TGj1JpuVGkdxz5GykdnEvS6Rh8SUVrARvZLCY"
PROPOSAL = "PtUSHuaiA2pg9vB3Lruk6qkuvu55J41qxECxUuNRXj3HDFmykQy"
KINDS = ("baked", "rewards", "delegator", "vote", "missed", "stopped", "disk",
         "octez", "activation", "payout", "summary")


def example(now, scope):
    def entry(kind, blocks, value=0):
        return dict(Kind=kind, Time=now + 6*blocks, Level=LEVEL + blocks, Value=value)

    today = datetime.fromtimestamp(now, timezone.utc).date()
    schedule = [entry("attestation", 9), entry("baking", 15),
                entry("cycle", 8192-POSITION, CYCLE),
                dict(Kind="payout", Time=now+86400, Level=0, Value=0),
                entry("activation", 53642, 42)]
    items = [dict(ID=93-i, Kind=kind, Time=now-age, Value=value, Read=i >= 2)
             for i, (kind, age, value) in enumerate((
                 ("baked", 180, LEVEL-30), ("delegator", 540, 2), ("rewards", 3930, CYCLE-1),
                 ("missed", 5600, 1), ("octez", 6500, 0), ("disk", 9400, 9)))]
    report = dict(Date=today.isoformat(), Observed=14400, Running=14280, Baked=1,
                  Attested=119, Missed=1, Rewards=3_420_000, Delegators=24, Joined=2)
    return dict(Scope=scope, Status="ready", Problem="", Testing=False, Tested=False,
                Native=False, Enabled=list(KINDS), PayoutAt=now+86400, PayoutDays=7,
                Calendar=schedule, Items=items, Unread=2, Today=report,
                Yesterday=dict(report, Date=(today-timedelta(days=1)).isoformat(),
                               Observed=86400, Running=86400, Attested=410, Missed=0,
                               Baked=3, Rewards=7_123_456, Joined=1, Delegators=22),
                Phase="adoption", Proposal=PROPOSAL, Readiness="upgrade", Updated=now)


def dashboard(state, lang):
    mainnet = lang in ("en", "ja")
    network = "mainnet" if mainnet else "shadownet"
    chain = "NetXdQprcVkpaWU" if mainnet else "NetXsqzbfFenSTS"
    now = int(time.time())
    state["Config"].update(Network=network, Wizard="dashboard", Advanced=False, Address=BAKER,
                           Consent=True, Policy="ac", Theme="light" if mainnet else "dark")
    state["Node"].update(ChainID=chain, Protocol=PROTOCOL, Synced=True, Level=LEVEL, Peers=32)
    state["LocalKey"].update(State="ready", Address=KEY)
    state["Metrics"].update(NetworkLevel=LEVEL, Remaining=0, NodeBytes=24 << 30, Progress=100)
    state["Machine"].update(Memory=16 << 30, Disk=150 << 30)
    state.update(NetworkName=network, NetworkID=chain, Language=lang, LanguageRequired=False,
                 LocalNode=True, LocalServices=True, Fresh=False, Task="node", Phase="ready", Version="25.3",
                 Baker="running", BakerStartLevel=LEVEL-500, DAL="ready", DALPeers=9, Signer="ready",
                 ManagedSigner="ready", Protection="active", Battery=dict(Source="ac", Percent=100))
    state["Report"] = dict(address=BAKER, consensus=KEY, companion="", delegate="active", ready=True,
                           pending="", pendingCount=0, pendingCycle=0, forbidden=False,
                           level=LEVEL, cycle=CYCLE, cyclePosition=POSITION, blocksPerCycle=8192,
                           blockDelay=6, balance="3329.99", staked="6000", power="7109.99", missed=1,
                           dalAttested=42, dalAttestable=42, evidenceLevel=LEVEL-3, nextKind="attestation",
                           nextLevel=LEVEL+9, nextRound=0, nextTime=now+54)
    state["Dashboard"].update(Updated=now, Started=now-3000, Vote="pass",
                              Totals=dict(cycle=CYCLE, level=LEVEL-2, successful=119, assigned=120, missed=1))
    state["Updates"].update(Installed="25.3", Target="26.1", Octez="available", Block="running")
    state["Center"] = example(now, state["Center"]["Scope"])
    return state["Center"]


def layout(page, lang, name, panel):
    expect(panel).to_be_visible()
    for width, height in ((390, 844), (1024, 704), (1440, 1024)):
        page.set_viewport_size({"width": width, "height": height})
        page.locator("main, .app").evaluate_all("els => els.forEach(e => e.scrollTop = 0)")
        for box in (page.locator("body"), page.locator("main"), panel):
            assert box.evaluate("e => e.scrollWidth <= e.clientWidth + 1"), (lang, width, name, box)
        if name in ("simple", "advanced") and width <= 1024:
            # В компактной шапке только эта иконка обозначает выбор языка.
            expect(page.locator("header .desktopLanguage svg:first-child")).to_be_visible()
            expect(page.get_by_test_id("events-bell")).to_be_visible()
        content = panel.inner_text()
        assert all(x not in content for x in ("NaN", "undefined", "Infinity", "Invalid Date", "1970")), content
        if lang in ("ru", "en") and width in (390, 1440) and (folder := os.getenv("BAKER_SHOTS")):
            Path(folder).mkdir(parents=True, exist_ok=True)
            if name in ("simple", "advanced"):
                panel.scroll_into_view_if_needed()
            page.mouse.move(1, 1)
            page.screenshot(path=Path(folder, f"{lang}-events-{name}-{width}.png"), animations="disabled")


def backend(home):
    # Реальный контроллер без узла, кошелька и доступа к внешним источникам.
    # Системные уведомления остаются выключенными во всех сеансах.
    with harness["local_api"](home) as call:
        call(cmd="language", value="ru")
        call(cmd="address", value=BAKER)
        initial = call()
        center = initial["Center"]
        assert not center["Native"] and not center["PayoutAt"]
        assert not center["Unread"] and not center["Items"] and not center["Calendar"]
        assert center["Status"] == "waiting" and not initial["Telegram"]["Enabled"]
        scope = center["Scope"]
        assert scope and "disk" in center["Enabled"]
        call(cmd="eventToggle", value=f"{scope}:disk:off", auth=False, expected=403)
        call(cmd="eventToggle", value=f"{scope}:unknown:on", expected=409)
        call(cmd="eventToggle", value="wrong:disk:off", expected=409)
        call(cmd="eventRead", value="wrong:all", expected=409)
        assert call()["Center"]["Enabled"] == center["Enabled"]
        result = call(cmd="eventToggle", value=f"{scope}:disk:off")["Center"]
        assert set(result["Enabled"]) == set(center["Enabled"]) - {"disk"}
        at = int(time.time()) + 172800
        for stamp, days in ((at, 8), (at-300000, 7), (at+400*86400, 0), (0, 7)):
            call(cmd="eventPayout", value=f"{scope}:{stamp}:{days}", expected=409)
        assert not call()["Center"]["PayoutAt"]
        saved = call(cmd="eventPayout", value=f"{scope}:{at}:7")["Center"]
        assert (saved["PayoutAt"], saved["PayoutDays"]) == (at, 7)
        assert [(a["Kind"], a["Time"]) for a in saved["Calendar"]] == [("payout", at)]
    with harness["local_api"](home) as call:
        state = call()
        restored = state["Center"]
        assert "disk" not in restored["Enabled"] and not restored["Native"]
        assert (restored["PayoutAt"], restored["PayoutDays"]) == (at, 7)
        assert state["Phase"] == "idle" and state["Baker"] == state["DAL"] == "off"
        assert not state["Telegram"]["Enabled"]
        other = call(cmd="address", value=KEY)["Center"]
        assert other["Scope"] != restored["Scope"] and "disk" in other["Enabled"]
        assert not other["PayoutAt"] and not other["Items"]
        call(cmd="eventPayout", value=restored["Scope"]+":0:0", expected=409)
        assert call(cmd="address", value=BAKER)["Center"]["PayoutAt"] == at

    # Моделируем две пропущенные даты во время простоя. Проверяем уведомление
    # без запуска выплат. Меняем только журнал временного профиля после выхода.
    journal = harness["profile_dir"](home) / f"events-shadownet-{BAKER}.json"
    assert journal.stat().st_mode & 0o777 == 0o600
    record = json.loads(journal.read_text())
    assert not record["Native"]
    due = int(time.time()) - 8*86400
    record["PayoutAt"] = due
    journal.write_text(json.dumps(record))
    with harness["local_api"](home) as call:
        timeout = time.monotonic() + 12
        while True:
            state = call()
            view = state["Center"]
            if view["PayoutAt"] > due:
                break
            assert time.monotonic() < timeout, "Overdue reminder was not picked up"
            time.sleep(0.1)
        assert state["Phase"] == "idle" and state["Baker"] == state["DAL"] == "off"
        expected = (datetime.fromtimestamp(due) + timedelta(days=14)).timestamp()
        assert view["PayoutAt"] == expected and view["PayoutDays"] == 7
        notices = [n for n in view["Items"] if n["Kind"] == "payout"]
        assert len(notices) == 1 and not notices[0]["Read"] and view["Unread"] >= 1
        value = view["Scope"] + ":" + str(notices[0]["ID"])
        result = call(cmd="eventRead", value=value)["Center"]
        assert result["Unread"] == view["Unread"]-1
        assert not call(cmd="eventPayout", value=view["Scope"]+":0:0")["Center"]["Calendar"]
    with harness["local_api"](home) as call:
        final = call()["Center"]
        notices = [n for n in final["Items"] if n["Kind"] == "payout"]
        assert len(notices) == 1 and notices[0]["Read"] and not final["PayoutAt"]
    print("Local Events permissions, profile guards, reminders, inbox and restart OK")


def check(browser, origin, state, lang):
    view = dashboard(state, lang)
    scope = view["Scope"]
    errors, commands = [], []
    static = {origin + path for path in ("/", "/main.css", "/main.js", "/logo.svg", "/favicon.ico")}

    # Только статические файлы поступают с локального сервера. Все действия
    # перехватываются, включая проверку системных уведомлений.
    def route(r):
        req = r.request
        if req.url == origin + "/api/action" and req.method == "POST":
            data = req.post_data_json
            cmd, value = data["Cmd"], data["Value"]
            commands.append((cmd, value))
            if cmd == "dashboardMode":
                state["Config"]["Advanced"] = value == "advanced"
            elif cmd == "eventRead":
                ids = value.rsplit(":", 1)[-1]
                for item in view["Items"]:
                    if ids in ("all", str(item["ID"])):
                        item["Read"] = True
                view["Unread"] = sum(not i["Read"] for i in view["Items"])
            elif cmd == "eventNative":
                view["Native"] = value.endswith(":on")
            elif cmd == "eventToggle":
                _, kind, flag = value.rsplit(":", 2)
                if flag == "off":
                    view["Enabled"].remove(kind)
                else:
                    view["Enabled"].append(kind)
            elif cmd == "eventPayout":
                _, stamp, days = value.rsplit(":", 2)
                view.update(PayoutAt=int(stamp), PayoutDays=int(days))
            elif cmd == "eventTest":
                view.update(Tested=True)
            elif cmd != "eventRefresh":
                errors.append("Unexpected command " + cmd)
        elif req.method == "GET" and req.url in static:
            return r.continue_()
        elif req.url != origin + "/api/state" or req.method != "GET":
            errors.append("Unexpected request")
            return r.abort()
        state["Report"]["headTime"] = state["Node"]["HeadTime"] = datetime.now(timezone.utc).isoformat()
        r.fulfill(json=state)

    page = browser.new_page(viewport={"width": 1440, "height": 1024}, service_workers="block", timezone_id="UTC")
    page.set_default_timeout(6000)
    page.on("pageerror", lambda exc: errors.append(str(exc)))
    page.context.route("**/*", route)
    page.goto(origin)
    expect(page.locator("html")).to_have_attribute("lang", lang)
    expect(page.locator("html")).to_have_attribute("data-theme", state["Config"]["Theme"])
    test_id = page.get_by_test_id

    def get(name):
        return test_id("events-" + name)

    def send(button, cmd, value):
        assert not commands, (lang, commands)
        with page.expect_response(origin + "/api/action"):
            button.click()
        assert commands == [(cmd, value)], (lang, commands, cmd, value)
        commands.clear()

    def refresh(**fields):
        view.update(fields)
        with page.expect_response(origin + "/api/state"):
            page.evaluate("window.dispatchEvent(new Event('focus'))")
        page.evaluate("new Promise(done => requestAnimationFrame(() => requestAnimationFrame(done)))")

    preview = test_id("calendar-preview")
    expect(preview).to_have_attribute("data-mode", "simple")
    expect(get("attestation")).to_be_visible()
    layout(page, lang, "simple", preview)
    send(page.locator(".db-mode button").last, "dashboardMode", "advanced")
    expect(preview).to_have_attribute("data-mode", "advanced")
    expect(get("baking")).to_be_visible()
    layout(page, lang, "advanced", preview)
    test_id("calendar-open").click()
    expect(get("nav")).to_have_attribute("aria-current", "page")
    for kind in ("attestation", "baking", "cycle", "payout", "activation"):
        expect(get(kind)).to_be_visible()
    expect(get("protocol")).to_contain_text(PROPOSAL)
    expect(get("update")).to_be_visible()
    title = page.locator("main h1").inner_text()
    layout(page, lang, "calendar", get("page"))
    send(get("refresh"), "eventRefresh", scope)
    # Переход на страницу обновлений не даёт согласия на остановку служб.
    get("update").click()
    expect(test_id("updates-page")).to_be_visible()
    get("nav").click()
    get("tab-calendar").click()
    get("governance").click()
    expect(test_id("governance-page")).to_be_visible()
    assert not commands
    get("nav").click()
    get("tab-calendar").click()
    refresh(Status="stale")
    expect(get("payout")).to_be_visible()
    for kind in ("attestation", "baking", "cycle", "activation"):
        expect(get(kind)).to_have_count(0)
    refresh(Status="ready", Phase="exploration", Proposal=PROPOSAL, Readiness="none",
            Calendar=[dict(Kind="vote", Time=int(time.time())+7200, Level=LEVEL+1200, Value=43)])
    expect(get("vote")).to_be_visible()
    expect(get("activation")).to_have_count(0)
    expect(get("protocol")).not_to_contain_text(PROPOSAL)
    # Не показываем истёкшие права. Отсутствие прогноза не превращается в 1970 год.
    refresh(Calendar=[dict(Kind="baking", Time=0, Level=LEVEL, Value=0),
                      dict(Kind="reserve", Time=0, Level=LEVEL+11, Value=2)])
    expect(get("baking")).to_have_count(0)
    expect(get("reserve")).to_be_visible()
    expect(get("reserve")).not_to_contain_text("1970")
    refresh(Calendar=[])
    expect(get("empty")).to_be_visible()
    for status in ("loading", "waiting", "error"):
        refresh(Status=status)
        expect(get("sync")).to_be_visible()
        expect(get("empty")).to_have_count(0)
    refresh(Status="ready")

    page.locator('aside nav button[data-page="0"]').click()
    get("bell").click()
    expect(get("item")).to_have_count(6)
    expect(get("read")).to_have_count(2)
    layout(page, lang, "inbox", get("page"))
    get("filter-unread").click()
    expect(get("item")).to_have_count(2)
    send(get("read").first, "eventRead", scope+":93")
    expect(get("item")).to_have_count(1)
    send(get("read-all"), "eventRead", scope+":all")
    expect(get("item")).to_have_count(0)
    get("filter-all").click()
    expect(page.locator('[data-testid="events-item"][data-read="true"]')).to_have_count(6)

    get("tab-report").click()
    get("report-today").click()
    expect(get("page")).to_contain_text("XTZ")
    today = get("page").inner_text()
    layout(page, lang, "report", get("page"))
    get("report-yesterday").click()
    expect(get("page")).to_contain_text("410")
    assert get("page").inner_text() != today
    empty = dict(Date="", Observed=0, Running=0, Baked=-1, Attested=-1, Missed=-1,
                 Rewards=-1, Delegators=-1, Joined=-1)
    refresh(Yesterday=dict(empty, Date=view["Yesterday"]["Date"], Rewards=1_000_000))
    expect(get("report")).to_contain_text("1 XTZ")
    expect(get("report").locator(".ec-report-bar strong")).to_have_text("—")
    refresh(Yesterday=empty)
    expect(get("report-empty")).to_be_visible()
    expect(get("page")).not_to_contain_text("410")
    expect(get("page")).not_to_contain_text("-1")

    get("tab-calendar").click()
    get("configure").click()
    expect(get("system")).to_have_attribute("aria-checked", "false")
    expect(get("test")).to_be_disabled()
    refresh(Problem="storage")
    expect(get("page").get_by_role("alert")).to_be_visible()
    for button in ("system", "schedule-remove", "category-baked"):
        expect(get(button)).to_be_disabled()
    refresh(Problem="")
    send(get("system"), "eventNative", scope+":on")
    expect(get("system")).to_have_attribute("aria-checked", "true")
    for kind in KINDS:
        expect(get("category-"+kind)).to_have_attribute("aria-checked", "true")
    send(get("category-baked"), "eventToggle", scope+":baked:off")
    expect(get("category-baked")).to_have_attribute("aria-checked", "false")
    send(get("test"), "eventTest", scope)
    expect(get("page").get_by_role("status")).to_be_visible()
    layout(page, lang, "settings", get("page"))
    send(get("system"), "eventNative", scope+":off")
    expect(get("test")).to_be_disabled()
    when = datetime.now(timezone.utc).replace(hour=12, minute=0, second=0, microsecond=0)
    get("schedule-time").fill((when-timedelta(days=1)).strftime("%Y-%m-%dT%H:%M"))
    expect(get("schedule-save")).to_be_disabled()
    when += timedelta(days=2)
    get("schedule-time").fill(when.strftime("%Y-%m-%dT%H:%M"))
    get("schedule-days").select_option("14")
    send(get("schedule-save"), "eventPayout", f"{scope}:{int(when.timestamp())}:14")
    send(get("schedule-remove"), "eventPayout", scope+":0:0")
    assert not errors and not commands, (lang, errors, commands)
    page.close()
    print(lang, state["Config"]["Theme"], "Events previews, calendar, inbox, reports and settings OK")
    return title


if __name__ == "__main__":
    with tempfile.TemporaryDirectory() as home:
        backend(home)
    with tempfile.TemporaryDirectory() as home, sync_playwright() as pw, harness["controller"](home) as (origin, token):
        api = pw.request.new_context(extra_http_headers={"Authorization": "Bearer " + token})
        initial = api.get(origin + "/api/state", max_redirects=0)
        assert initial.status == 200 and initial.json()["Center"]["Scope"]
        browser = pw.chromium.launch(executable_path=os.getenv("CHROMIUM_BIN"))
        try:
            titles = {check(browser, origin, initial.json(), lang) for lang in ("ru", "en", "es", "fr", "ja")}
            assert len(titles) == 5 and all(titles), titles
        finally:
            browser.close()
