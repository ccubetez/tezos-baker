"""Offline desktop UI test. Run python3 scripts/auto-smoke.py /path/to/tezos-baker on Linux."""
from datetime import datetime, timezone
import json
import os
from pathlib import Path
import subprocess
import sys
import tempfile
import time

from playwright.sync_api import sync_playwright, expect


# Публичные тестовые значения из wallet-smoke. Ни одна команда не доходит до контроллера.
ADDRESS = "tz1KuxKxPSnwLiTqZ37LRw6AXUt553ouPvEY"
KEY = "tz1PNv89mrNEwFfiUC2kfBNPqw3UmsgstcEX"
PUBLIC_KEY = "edpktfYsKU8VnfSYBFmLa99mxsLtjwZsmv52KsQn4tscpyYxJWA91m"
PROTOCOL = "PtUSHuaiA2pg9vB3Lruk6qkuvu55J41qxECxUuNRXj3HDFmykQy"


def check(browser, origin, state, lang, mainnet):
    network = "mainnet" if mainnet else "shadownet"
    chain = "NetXdQprcVkpaWU" if mainnet else "NetXsqzbfFenSTS"
    state.update(NetworkName=network, NetworkID=chain, Language=lang, LanguageRequired=False, Fresh=True)
    state["Config"].update(Network=network, Consent=False)
    state["Machine"]["Disk"] = 250 * 2**30
    commands, errors = [], []

    def route(r):
        req = r.request
        if req.url == origin + "/api/action":
            cmd, value = req.post_data_json["Cmd"], req.post_data_json["Value"]
            commands.append((cmd, value))
            if cmd == "wizard":
                state["Config"].update(Wizard=value, WatchOnly=value == "existing")
            elif cmd == "planSetup":
                kinds = ["planNode", "planServices"]
                if not value:
                    kinds.append("planSnapshot")
                items = [dict(Kind=k, Size=2**20, Title=k, Hash="B" * 51 if k == "planSnapshot" else "")
                         for k in kinds]
                state["Offer"] = dict(Kind=cmd, Items=items, Size=len(items) * 2**20,
                                      Approval=f"review-{len(commands)}", SkipSnapshot=bool(value))
            elif cmd == "cancelOffer":
                state["Offer"] = None
            elif cmd == "policy":
                state["Config"].update(Consent=True, Policy=value)
            elif cmd == "confirmSetup":
                state.update(Offer=None, Task="node", Phase="sync", Fresh=False,
                             Version="26.0", LocalNode=True, LocalServices=True)
            elif cmd == "launch":
                state.update(LaunchStage="dal", DAL="waiting", LaunchError="", LaunchNonce="next")
            elif cmd == "launchCold":
                state.update(LaunchStage="node", Task="node", Phase="starting", LaunchError="", LaunchNonce="next")
            elif cmd == "cancelLaunch":
                state.update(LaunchStage="", LaunchError="cancelled", DAL="off", DALPeers=0, ManagedSigner="off")
            elif cmd == "bakeStop":
                state.update(Baker="off")
        elif req.url != origin + "/api/state":
            if req.method == "GET" and req.url.startswith(origin + "/"):
                return r.continue_()
            return r.abort()
        r.fulfill(json=state)

    page = browser.new_page(viewport={"width": 1080, "height": 704})
    page.set_default_timeout(5000)
    page.on("pageerror", lambda e: errors.append(str(e)))
    page.route("**/*", route)

    def refresh(**fields):
        state.update(fields)
        page.evaluate("window.dispatchEvent(new Event('focus'))")

    page.goto(origin)
    page.locator(".wizChoices button").first.click()
    plan = page.locator(".setupPlan")
    expect(plan).to_be_visible()
    expect(plan.locator(".setupDownloads li")).to_have_count(3)
    assert commands == [("wizard", "new"), ("planSetup", "")]
    plan.locator(".setupCancel").click()
    expect(page.locator(".setupAuto")).to_be_enabled()
    assert commands[2:] == [("cancelOffer", "")]
    page.locator(".setupGenesis" if mainnet else ".setupAuto").click()
    expect(plan).to_be_visible()
    assert commands[3:] == [("planSetup", "genesis" if mainnet else "")]
    approval = state["Offer"]["Approval"]
    expect(plan.locator(".setupDownloads li")).to_have_count(2 if mainnet else 3)
    plan.get_by_role("radio").last.check()
    plan.locator(".primary").click()
    expect(plan).to_have_count(0)
    assert commands[4:] == [("policy", "off"), ("confirmSetup", approval)]
    commands.clear()
    expect(page.locator(".quickStart")).to_have_count(0)

    # После синхронизации, регистрации и активации отдельного ключа.
    now = datetime.now(timezone.utc).isoformat()
    state["Config"]["Address"] = ADDRESS
    synced = dict(state["Node"], ChainID=chain, Synced=True, HeadTime=now, Protocol=PROTOCOL, Level=10000)
    report = dict(address=ADDRESS, consensus=KEY, companion="", delegate="active", ready=True,
                  pendingCount=0, missed=0, headTime=now)
    state["LocalKey"].update(State="ready", Address=KEY, PublicKey=PUBLIC_KEY)
    refresh(Phase="ready", Node=synced, Report=report, LaunchNonce="once")
    start = page.locator(".quickStart")
    panel = page.locator(".quickLaunch")
    checks = panel.get_by_role("checkbox")
    payload = f"confirmed:{chain}:{ADDRESS}:{KEY}::pass:{network}"

    def approve():
        expect(start).to_be_disabled()
        expect(checks).to_have_count(2 if mainnet else 1)
        panel.locator("select").select_option("pass")
        expect(start).to_be_disabled()
        checks.first.check()
        if mainnet:
            expect(start).to_be_disabled()
            checks.last.check()
        expect(start).to_be_enabled()
        assert not commands
        start.click()

    approve()
    progress = panel.locator("progress")
    expect(progress).to_have_attribute("value", "1")
    assert commands == [("launch", payload + ":once")]
    refresh(LaunchStage="signer", DAL="ready", DALPeers=3, ManagedSigner="starting")
    expect(progress).to_have_attribute("value", "2")
    if lang in ("fr", "ja"):
        refresh(LaunchStage="verify", ManagedSigner="ready")
        expect(progress).to_have_attribute("value", "3")
        refresh(LaunchStage="baker", Signer="ready", Baker="starting")
        expect(progress).to_have_attribute("value", "4")
        refresh(LaunchStage="", Baker="running")
        expect(panel).to_have_count(0)
        page.locator(".wizFoot .wizPrimary").click()
        expected = "bakeStop"
    else:
        panel.locator(".quickProgress button").click()
        expected = "cancelLaunch"
    expect(start).to_be_disabled()
    assert commands[1:] == [(expected, "")]
    expect(checks.first).not_to_be_checked()
    expect(panel.locator("select")).to_have_value("")
    state["Config"].update(Wizard="existing", WatchOnly=True)
    refresh()
    expect(panel).to_have_count(0)

    # Повторный запуск настроенного профиля с остановленным узлом.
    if lang in ("ru", "en"):
        commands.clear()
        state["Config"].update(Wizard="dashboard" if mainnet else "new", WatchOnly=False)
        stopped = dict(synced, ChainID="", Synced=False, Level=0, HeadTime="", Protocol="")
        refresh(Phase="idle", Task="", Node=stopped, Report=None, LaunchError="", LaunchNonce="cold")
        approve()
        expect(progress).to_be_visible()
        expect(progress).to_have_js_property("position", -1)
        assert commands == [("launchCold", payload + ":cold")]
        refresh(Phase="ready", Node=synced, Report=report, LaunchStage="dal", DAL="waiting")
        expect(progress).to_have_attribute("value", "1")
        panel.locator(".quickProgress button").click()
        expect(start).to_be_disabled()
        assert commands[1:] == [("cancelLaunch", "")]
    assert not errors, errors
    page.close()
    print(lang, network, "automatic setup, consent, launch and", expected, "OK")


with tempfile.TemporaryDirectory() as home, sync_playwright() as pw:
    env = dict(PATH=os.defpath, HOME=home, XDG_CONFIG_HOME=home, LC_ALL="en",
               HTTP_PROXY="http://127.0.0.1:0", HTTPS_PROXY="http://127.0.0.1:0")
    browser = pw.chromium.launch(executable_path=os.getenv("CHROMIUM_BIN"))
    proc = subprocess.Popen([str(Path(sys.argv[1]).resolve()), "--background"], env=env, cwd=home)
    try:
        session = Path(home, "TezosBaker", "session.json")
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
        for lang in ("ru", "en", "es", "ja", "fr"):
            check(browser, origin, initial.json(), lang, lang in ("en", "ja"))
    finally:
        proc.terminate()
        proc.wait(timeout=10)
        browser.close()
