"""Offline Ledger preflight and packaged UI. No USB device, Octez, RPC or wallet required."""
from datetime import datetime, timezone
import json
import os
from pathlib import Path
import runpy
import tempfile

from playwright.sync_api import expect, sync_playwright


harness = runpy.run_path(str(Path(__file__).with_name("delegators-smoke.py")))
BAKER, KEY = harness["DELEGATE"], harness["LEFT"]
PUBLIC_KEY = "edpktfYsKU8VnfSYBFmLa99mxsLtjwZsmv52KsQn4tscpyYxJWA91m"
PROTOCOL = "PtUSHuaiA2pg9vB3Lruk6qkuvu55J41qxECxUuNRXj3HDFmykQy"


def backend(home):
    # Только заведомо заблокированные операции в чистом профиле без Octez.
    with harness["local_api"](home) as call:
        call(cmd="language", value="en")
        state = call(cmd="address", value=BAKER)
        view = state["Ledger"]
        scope = view["Scope"]
        assert not state["LocalServices"] and view["Block"] == "install"
        assert scope and view["Index"] == 2 and state["NetworkName"] == "shadownet"
        assert not view["Selected"] and not view["Busy"] and not view["Verified"]
        call(cmd="ledgerScan", value=scope, auth=False, expected=403)
        for cmd in ("ledgerScan", "ledgerPair", "ledgerCheck", "ledgerLocal", "ledgerCancel"):
            call(cmd=cmd, value="wrong", expected=409)
        for cmd in ("ledgerScan", "ledgerPair", "ledgerCheck", "ledgerLocal", "ledgerUnknown"):
            call(cmd=cmd, value=scope, expected=409)
        other = call(cmd="address", value=KEY)["Ledger"]
        assert other["Scope"] != scope
        call(cmd="ledgerPair", value=scope, expected=409)
        watch = call(cmd="wizard", value="existing")
        assert watch["Config"]["WatchOnly"] and watch["Ledger"]["Block"] == "watch"
        call(cmd="ledgerScan", value=watch["Ledger"]["Scope"], expected=409)
        final = call()
        assert not final["Ledger"]["Selected"] and not final["Ledger"]["Busy"]
        assert final["LocalKey"]["State"] == "none" and not final["Wallet"]["Connected"]
        assert final["Baker"] == final["ManagedSigner"] == final["DAL"] == "off"

    # Имитируем восстановленный профиль без файлов Octez. Устройство не опрашивается,
    # ссылка не покидает контроллер, возврат на локальный ключ только по команде.
    config = harness["profile_dir"](home) / "config.json"
    saved = json.loads(config.read_text())
    uri = "ledger://test-fixture-no-device/ed25519/2h/0h"
    saved.update(Address=BAKER, Wizard="dashboard", WatchOnly=False,
                 Hardware=dict(Network="shadownet", Manager=BAKER, Address=KEY, PublicKey=PUBLIC_KEY, URI=uri))
    config.write_text(json.dumps(saved))
    with harness["local_api"](home) as call:
        restored = call()
        view = restored["Ledger"]
        assert view["Selected"] and not view["Verified"] and not view["Authorized"]
        assert view["Problem"] == "storage" and restored["LocalKey"]["State"] == "blocked"
        assert uri not in json.dumps(restored)
        call(cmd="ledgerLocal", value=scope, expected=409)
        assert call()["Ledger"]["Selected"]
        local = call(cmd="ledgerLocal", value=view["Scope"])
        assert not local["Ledger"]["Selected"] and local["LocalKey"]["State"] == "none"
        assert local["Config"]["Address"] == BAKER and local["Baker"] == "off"
    assert not json.loads(config.read_text()).get("Hardware")
    print("Ledger preflight, authorization, profile, recovery and observation guards OK")


def layout(page, lang, name, panel):
    expect(panel).to_be_visible()
    for width, height in ((390, 844), (1024, 704), (1440, 1000)):
        page.set_viewport_size({"width": width, "height": height})
        for box in (page.locator("body"), page.locator("main, .wizMain"), panel):
            assert box.evaluate("e => e.scrollWidth <= e.clientWidth + 1"), (lang, width, name, box)
    text = panel.inner_text()
    assert all(x not in text for x in ("undefined", "NaN", "Invalid Date", "Infinity", "{net}")), text
    if lang == "ru" and (folder := os.getenv("BAKER_SHOTS")):
        Path(folder).mkdir(parents=True, exist_ok=True)
        if name == "review":
            page.set_viewport_size({"width": 1440, "height": 1180})
            page.locator(".wizMain").evaluate("e => e.scrollTop = 0")
        else:
            panel.evaluate("e => e.scrollIntoView({block: 'center'})")
        page.mouse.move(1, 1)
        page.screenshot(path=Path(folder, f"{lang}-ledger-{name}.png"), animations="disabled")


def check(browser, origin, state, lang):
    mainnet = lang in ("en", "ja")
    network = "mainnet" if mainnet else "shadownet"
    chain = "NetXdQprcVkpaWU" if mainnet else "NetXsqzbfFenSTS"
    theme, index = ("light", 1) if mainnet else ("dark", 2)
    state["Config"].update(Network=network, Wizard="new", Address=BAKER, Theme=theme, Consent=True, Watchdog=True)
    state["Watchdog"].update(Enabled=True, Recovery=False, Status="healthy")
    state["Node"].update(ChainID=chain, Protocol=PROTOCOL, Synced=True, Level=harness["LEVEL"], Peers=32)
    state.update(NetworkName=network, NetworkID=chain, Language=lang, LanguageRequired=False,
                 LocalNode=True, LocalServices=True, Fresh=False, Task="node", Phase="ready",
                 Version="26.1", LaunchNonce="once")
    state["Report"] = dict(address=BAKER, consensus=BAKER, companion="", delegate="active", ready=True,
                           pending="", pendingCount=0, pendingCycle=0, forbidden=False,
                           level=harness["LEVEL"], cycle=harness["CYCLE"], cyclePosition=harness["POSITION"],
                           blocksPerCycle=8192, blockDelay=6, balance="3330", staked="6000", power="7109",
                           minimumStake="600", minimumPower="6000", missed=0)
    idle = dict(Scope=network+"-idle", Selected=False, Busy=False, Stage="idle", Problem="", Block="",
                Index=index, Model="", Version="", Address="", PublicKey="", Authorized=False, Verified=False)
    view = state["Ledger"] = idle.copy()
    candidate = dict(Stage="review", Busy=False, Scope=network+"-review", Model="Ledger Nano S Plus",
                     Version="2.5.0", Address=KEY, PublicKey=PUBLIC_KEY)
    errors, commands = [], []
    static = {origin + path for path in ("/", "/main.css", "/main.js", "/logo.svg", "/favicon.ico")}

    # Разрешаем только загрузку интерфейса. Даже переход в Temple остаётся внутри теста.
    def route(r):
        req = r.request
        if req.url == origin + "/api/action" and req.method == "POST":
            data = req.post_data_json
            commands.append(data)
            cmd = data["Cmd"]
            if cmd == "wizard":
                state["Config"]["Wizard"] = data["Value"]
            elif cmd == "ledgerScan":
                view.update(Stage="scan", Busy=True)
            elif cmd == "ledgerPair":
                view.update(Stage="authorize", Busy=True)
            elif cmd == "ledgerCheck":
                view.update(Stage="check", Busy=True, Problem="")
            elif cmd == "launch":
                state.update(LaunchStage="dal", DAL="waiting", LaunchNonce="next")
            elif cmd in ("ledgerCancel", "ledgerLocal"):
                view.update(idle)
                state["LocalKey"].update(State="none", Address="", PublicKey="")
            if cmd.startswith("ledger"):
                view["Scope"] += "-new"
        elif req.method == "GET" and req.url in static:
            return r.continue_()
        elif req.url != origin + "/api/state" or req.method != "GET":
            errors.append("Unexpected request")
            return r.abort()
        state["Report"]["headTime"] = state["Node"]["HeadTime"] = datetime.now(timezone.utc).isoformat()
        state["Unlock"]["Busy"] = bool(view["Busy"] or view["Stage"] == "review"
                                       or state["LaunchStage"] or state["ManagedSigner"] == "starting")
        r.fulfill(json=state)

    page = browser.new_page(viewport={"width": 1440, "height": 1000}, service_workers="block")
    page.set_default_timeout(6000)
    page.on("pageerror", lambda exc: errors.append(str(exc)))
    page.context.route("**/*", route)
    page.goto(origin)
    expect(page.locator("html")).to_have_attribute("lang", lang)
    expect(page.locator("html")).to_have_attribute("data-theme", theme)

    def get(name):
        return page.get_by_test_id("ledger-" + name)

    def send(button, cmd, value=None):
        expected = dict(Cmd=cmd, Value=view["Scope"] if value is None else value)
        assert not commands, (lang, commands)
        with page.expect_response(origin + "/api/action"):
            button.click()
        assert commands == [expected], (lang, commands, expected)
        commands.clear()

    def refresh(**fields):
        view.update(fields)
        with page.expect_response(origin + "/api/state"):
            page.evaluate("window.dispatchEvent(new Event('focus'))")
        page.evaluate("new Promise(done => requestAnimationFrame(() => requestAnimationFrame(done)))")

    panel, quick = get("panel"), page.locator(".quickStart")
    expect(page.locator(".wizMain")).to_be_visible()
    expect(get("scan")).to_be_enabled()
    label = get("scan").inner_text()
    send(get("scan"), "ledgerScan")
    expect(get("cancel")).to_be_enabled()
    expect(get("pair")).to_have_count(0)
    send(get("cancel"), "ledgerCancel")
    send(get("scan"), "ledgerScan")
    refresh(**candidate)
    for field in (BAKER, KEY, PUBLIC_KEY, chain, f"m/44'/1729'/{index}'/0'"):
        expect(panel).to_contain_text(field)
    expect(get("pair")).to_be_disabled()
    layout(page, lang, "review", panel)
    get("consent").check()
    expect(get("pair")).to_be_enabled()
    # Чужая сеть или повторное использование ключа кошелька запрещают привязку.
    refresh(Index=3-index)
    expect(get("consent")).to_be_disabled()
    expect(get("pair")).to_be_disabled()
    refresh(Index=index, Address=BAKER)
    expect(get("consent")).to_be_disabled()
    expect(get("pair")).to_be_disabled()
    # Согласие не должно переноситься на новый запрос.
    send(get("cancel"), "ledgerCancel")
    send(get("scan"), "ledgerScan")
    candidate["Scope"] += "-next"
    refresh(**candidate)
    expect(get("consent")).not_to_be_checked()
    expect(get("pair")).to_be_disabled()
    get("consent").check()
    send(get("pair"), "ledgerPair")
    expect(get("cancel")).to_have_count(0)
    expect(quick).to_have_count(0)
    state["LocalKey"].update(State="ready", Address=KEY, PublicKey=PUBLIC_KEY)
    refresh(Selected=True, Authorized=True, Verified=True, Busy=False, Stage="ready", Scope=network+"-paired")
    expect(page.locator(".wizRows")).to_contain_text(PUBLIC_KEY)
    expect(quick).to_have_count(0)
    send(page.locator(".wizFoot .wizPrimary"), "openTemple", "bind")

    # Вручную проверяем Ledger после активации ключа в блокчейне.
    state["Report"]["consensus"] = KEY
    refresh(Verified=False, Stage="lost", Problem="lost")
    expect(get("problem")).to_be_visible()
    expect(page.locator(".quickStart:enabled")).to_have_count(0)
    send(get("check"), "ledgerCheck")
    expect(quick).to_have_count(0)
    refresh(Stage="ready", Verified=True, Busy=False)
    expect(quick).to_be_disabled()
    expect(page.locator(".unlockSettings, .unlockSummary, input[type=password]")).to_have_count(0)
    consent = page.locator(".quickLaunch").get_by_role("checkbox")
    expect(consent).to_have_count(2 if mainnet else 1)
    page.locator(".quickLaunch select").select_option("pass")
    consent.first.check()
    if mainnet:
        expect(quick).to_be_disabled()
        consent.last.check()
    expect(quick).to_be_enabled()
    send(quick, "launch", f"confirmed:{chain}:{BAKER}:{KEY}::pass:{network}:once")
    expect(page.locator(".quickProgress")).to_be_visible()
    state.update(LaunchStage="", Baker="running", DAL="ready", DALPeers=4, Signer="ready", ManagedSigner="ready")
    refresh(Block="busy")
    expect(page.locator(".quickLaunch")).to_have_count(0)
    state.update(Baker="off", Signer="unknown", ManagedSigner="failed")
    refresh(Verified=False, Stage="lost", Problem="lost", Block="")
    expect(get("problem")).to_be_visible()
    expect(page.locator(".quickStart:enabled")).to_have_count(0)

    # На странице бейкера недоступный Ledger остаётся выбранным до явной смены.
    send(page.locator(".wizFoot .wizLink").first, "wizard", "dashboard")
    page.locator('aside nav button[data-page="2"]').click()
    expect(get("problem")).to_be_visible()
    expect(panel).to_contain_text(KEY)
    layout(page, lang, "lost", panel)
    send(get("check"), "ledgerCheck")
    state["Report"]["companion"] = harness["STAKER"]
    refresh(Verified=True, Stage="ready", Busy=False)
    expect(quick).to_have_count(0)
    state["Report"]["companion"] = ""
    refresh()
    expect(quick).to_be_disabled()
    expect(consent.first).not_to_be_checked()
    layout(page, lang, "ready", panel)
    page.locator('aside nav button[data-page="6"]').click()
    expect(page.get_by_test_id("watch-recover")).to_be_disabled()
    page.locator('aside nav button[data-page="4"]').click()
    expect(page.locator(".unlockSettings, .unlockLoginToggle")).to_have_count(0)
    page.locator('aside nav button[data-page="2"]').click()
    refresh(Block="busy")
    expect(get("local")).to_be_disabled()
    refresh(Block="install")
    expect(get("check")).to_be_disabled()
    expect(get("local")).to_be_enabled()
    get("local").click()
    send(get("local-confirm"), "ledgerLocal")
    expect(get("scan")).to_be_enabled()
    expect(quick).to_have_count(0)
    refresh(Block="vault")
    expect(get("block")).to_be_visible()
    expect(get("scan")).to_be_disabled()
    refresh(Block="")
    send(get("scan"), "ledgerScan")
    refresh(Stage="idle", Busy=False, Problem="multiple")
    expect(get("problem")).to_be_visible()
    expect(get("scan")).to_be_enabled()
    expect(get("pair")).to_have_count(0)
    assert not errors and not commands, (lang, errors, commands)
    page.close()
    print(lang, network, "Ledger wizard, approval, activation, disconnect and local switch OK")
    return label


if __name__ == "__main__":
    with tempfile.TemporaryDirectory() as home:
        backend(home)
    with tempfile.TemporaryDirectory() as home, sync_playwright() as pw, harness["controller"](home) as (origin, token):
        api = pw.request.new_context(extra_http_headers={"Authorization": "Bearer " + token})
        initial = api.get(origin + "/api/state", max_redirects=0)
        assert initial.status == 200 and initial.json()["Ledger"]
        browser = pw.chromium.launch(executable_path=os.getenv("CHROMIUM_BIN"))
        try:
            labels = {check(browser, origin, initial.json(), lang) for lang in ("ru", "en", "es", "fr", "ja")}
            assert len(labels) == 5 and all(labels), labels
        finally:
            browser.close()
