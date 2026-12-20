"""Exercise packaged update screens offline. All actions, including install, are mocked."""
import json
import os
from pathlib import Path
import subprocess
import sys
import tempfile
import time

from playwright.sync_api import expect, sync_playwright


def check(browser, origin, state, lang):
    mainnet = lang in ("en", "ja")
    network = "mainnet" if mainnet else "shadownet"
    chain = "NetXdQprcVkpaWU" if mainnet else "NetXsqzbfFenSTS"
    theme = "light" if mainnet else "dark"
    state["Config"].update(Network=network, Wizard="dashboard", WatchOnly=False, Theme=theme)
    state["Machine"].update(OS="linux" if mainnet else "darwin", Arch="arm64", Disk=150 << 30)
    state.update(NetworkName=network, NetworkID=chain, Language=lang, LanguageRequired=False,
                 LocalNode=True, LocalServices=True, Fresh=False, Task="", Phase="idle",
                 Version="26.0", Baker="off", DAL="off")
    state["Updates"] = u = dict(Current="1.0.0", Latest="", Preview=False, Size=0, Target="26.1",
                                Installed="26.0", Octez="available", Daily=False, Download=False,
                                Previews=False, Automatic=False, Checked=0, Task="", Done=0, Total=0,
                                Ready=False, Restart=False, Manual=False, Updated=False, Block="",
                                Error="", Nonce="check-1")
    commands, errors = [], []
    static = {origin + path for path in ("/", "/main.css", "/main.js", "/logo.svg", "/favicon.ico")}
    switches = ("Daily", "Download", "Previews", "Automatic")

    def route(r):
        req = r.request
        if req.url == origin + "/api/action" and req.method == "POST":
            data = req.post_data_json
            cmd, value = data["Cmd"], data["Value"]
            commands.append((cmd, value))
            if cmd.startswith("update") and cmd[6:] in switches:
                u[cmd[6:]] = value == "on"
            elif cmd == "updateCheck":
                u.update(Task="check", Error="")
            elif cmd == "updateFetch":
                u.update(Task="download", Done=u["Size"] // 2, Total=u["Size"], Error="")
            elif cmd == "updateCancel":
                u.update(Task="", Done=0, Total=0, Error="cancelled")
            elif cmd == "updateApply":
                u.update(Task="apply", Error="")
            elif cmd == "updateOctez":
                u.update(Task="octez", Done=250 << 20, Total=500 << 20, Error="")
        elif req.url != origin + "/api/state" or req.method != "GET":
            if req.method == "GET" and req.url in static:
                return r.continue_()
            errors.append("Unexpected network request")
            return r.abort()
        r.fulfill(json=state)

    page = browser.new_page(viewport={"width": 1280, "height": 850}, service_workers="block")
    page.set_default_timeout(5000)
    page.on("pageerror", lambda exc: errors.append(str(exc)))
    page.context.route("**/*", route)
    page.goto(origin)
    expect(page.locator("html")).to_have_attribute("lang", lang)
    expect(page.locator("html")).to_have_attribute("data-theme", theme)
    page.locator('aside nav button[data-page="7"]').click()
    title = page.locator("main h1").inner_text()

    def get(name):
        return page.get_by_test_id("updates-" + name)

    panel = get("page")

    def send(name, cmd, value=""):
        assert not commands, (lang, commands)
        with page.expect_response(origin + "/api/action"):
            get(name).click()
        assert commands == [(cmd, value)], (lang, name, commands)
        commands.clear()

    def refresh(**fields):
        u.update(fields)
        with page.expect_response(origin + "/api/state"):
            page.evaluate("window.dispatchEvent(new Event('focus'))")

    def layout(mode):
        for width, height in ((1024, 704), (1280, 850)):
            page.set_viewport_size({"width": width, "height": height})
            page.locator("main").evaluate("e => e.scrollTop = 0")
            for box in (page.locator("main"), panel):
                assert box.evaluate("e => e.scrollWidth <= e.clientWidth+1"), (lang, mode, width)
            assert all(x not in panel.inner_text() for x in ("NaN", "undefined", "Infinity"))
            if lang == "ru" and (directory := os.getenv("BAKER_SHOTS")):
                Path(directory).mkdir(parents=True, exist_ok=True)
                page.screenshot(path=Path(directory, f"ru-updates-{mode}-{width}.png"), animations="disabled")

    expect(panel).to_be_visible()
    expect(get("app")).to_contain_text(u["Current"])
    expect(get("app")).to_contain_text("Ledger")
    expect(get("app")).to_contain_text("Mainnet")
    expect(get("app")).to_contain_text("Shadownet")
    layout("stable")
    expect(get("app")).to_contain_text("Linux" if mainnet else "macOS")
    expect(get("octez")).to_contain_text("Mainnet" if mainnet else "Shadownet")
    expect(get("octez")).to_contain_text(u["Installed"])
    expect(get("octez")).to_contain_text(u["Target"])
    expect(get("download")).to_be_disabled()
    for opt in switches:
        expect(get(opt.lower())).not_to_be_checked()
        send(opt.lower(), "update" + opt, "on")
        expect(get(opt.lower())).to_be_checked()
    for opt in ("Previews", "Automatic"):
        send(opt.lower(), "update" + opt, "off")
        expect(get(opt.lower())).not_to_be_checked()

    # Во время проверки можно отменить запрос, но нельзя запустить установку.
    unchecked = get("app").inner_text()
    send("check", "updateCheck")
    expect(get("progress")).to_be_visible()
    expect(get("upgrade")).to_be_disabled()
    expect(get("daily")).to_be_disabled()
    refresh(Checked=int(time.time()), Task="")
    expect(get("progress")).to_have_count(0)
    expect(get("app")).not_to_have_text(unchecked)
    expect(get("fetch")).to_have_count(0)
    expect(get("apply")).to_have_count(0)
    layout("current")
    send("check", "updateCheck")
    expect(get("progress")).to_be_visible()
    refresh(Task="", Current="0.3.3" if mainnet else "0.3.2", Latest="1.0.0", Size=9 << 20, Nonce="download-2")
    expect(get("app")).to_contain_text(u["Current"])
    expect(get("app")).to_contain_text("1.0.0")
    expect(get("previews")).not_to_be_checked()
    expect(get("app").locator(".up-preview")).to_have_count(0)
    expect(get("fetch")).to_be_enabled()
    layout("available")

    send("fetch", "updateFetch", u["Nonce"])
    expect(get("progress")).to_contain_text("50%")
    expect(get("upgrade")).to_be_disabled()
    layout("progress")
    send("cancel", "updateCancel")
    expect(get("error")).to_be_visible()
    cancelled = get("error").inner_text()
    expect(get("fetch")).to_be_enabled()
    send("fetch", "updateFetch", u["Nonce"])
    expect(get("progress")).to_be_visible()
    refresh(Task="", Done=0, Total=0, Error="integrity")
    expect(get("error")).to_be_visible()
    expect(get("error")).not_to_have_text(cancelled)
    expect(get("apply")).to_have_count(0)
    layout("integrity")

    # При возобновлении бейкинга обе установки должны блокироваться.
    refresh(Error="", Ready=True, Nonce="verified-3")
    expect(get("apply")).to_be_enabled()
    expect(get("app")).to_contain_text("SHA-256")
    send("reveal", "updateReveal")
    get("apply").click()
    expect(get("confirm")).to_be_enabled()
    state.update(Task="node", Phase="ready", Baker="running", DAL="ready")
    refresh(Block="running")
    expect(get("confirm")).to_have_count(0)
    expect(get("apply")).to_be_disabled()
    expect(get("upgrade")).to_be_disabled()
    expect(get("overview")).to_be_visible()
    layout("running")
    state.update(Task="", Phase="idle", Baker="off", DAL="off")
    refresh(Block="wallet")
    expect(get("overview")).to_have_count(0)
    expect(get("apply")).to_be_disabled()
    expect(get("upgrade")).to_be_disabled()
    refresh(Block="watch")
    expect(get("apply")).to_be_enabled()
    expect(get("upgrade")).to_be_disabled()
    expect(get("automatic")).to_be_disabled()
    refresh(Block="", Octez="external")
    expect(get("upgrade")).to_have_count(0)
    expect(get("automatic")).to_be_disabled()
    refresh(Octez="available", Nonce="octez-4")
    expect(get("upgrade")).to_be_enabled()
    send("upgrade", "updateOctez", u["Nonce"])
    expect(get("progress")).to_contain_text("50%")
    expect(get("apply")).to_be_disabled()
    refresh(Task="", Done=0, Total=0, Octez="current", Installed=u["Target"], Updated=True)
    expect(get("upgrade")).to_have_count(0)
    expect(get("octez")).not_to_contain_text("26.0")

    # Отмена и смена пакета не должны отправлять updateApply.
    get("apply").click()
    expect(get("confirm")).to_be_visible()
    page.keyboard.press("Escape")
    expect(get("confirm")).to_have_count(0)
    get("apply").click()
    expect(get("confirm")).to_be_visible()
    refresh(Nonce="verified-5", Latest="1.0.1")
    expect(get("confirm")).to_have_count(0)
    refresh(Manual=True, Error="manual")
    expect(get("apply")).to_have_count(0)
    send("reveal", "updateReveal")
    refresh(Manual=False, Error="", Previews=True, Preview=True, Latest="1.0.2", Nonce="verified-6")
    expect(get("app").locator(".up-preview")).to_be_visible()
    get("apply").click()
    expect(page.get_by_role("dialog")).to_contain_text(u["Latest"])
    expect(page.get_by_role("dialog")).to_contain_text("Shadownet")
    layout("confirmation")
    send("confirm", "updateApply", u["Nonce"])
    expect(get("progress")).to_be_visible()
    expect(get("cancel")).to_have_count(0)
    expect(get("apply")).to_be_disabled()
    refresh(Task="", Restart=True, Block="restart")
    expect(get("quit")).to_be_enabled()
    expect(get("apply")).to_have_count(0)
    expect(get("check")).to_have_count(0)
    send("quit", "quit")
    assert not commands and not errors, (lang, commands, errors)
    page.close()
    print(lang, network, theme, "Updates controls, install guards and layout OK")
    return title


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
        titles = {check(browser, origin, initial.json(), lang) for lang in ("ru", "en", "es", "ja", "fr")}
        assert len(titles) == 5 and all(titles), titles
    finally:
        proc.terminate()
        proc.wait(timeout=10)
        browser.close()
