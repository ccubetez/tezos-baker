"""Offline passphrase controls. Run scripts/unlock-smoke.py with the Linux binary."""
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
PUBLIC_KEY = "edpktfYsKU8VnfSYBFmLa99mxsLtjwZsmv52KsQn4tscpyYxJWA91m"


def check(browser, origin, state, lang):
    mainnet = lang in ("en", "ja")
    network = "mainnet" if mainnet else "shadownet"
    chain = "NetXdQprcVkpaWU" if mainnet else "NetXsqzbfFenSTS"
    approval = "confirmed-mainnet" if mainnet else "confirmed"
    state.update(Language=lang, LanguageRequired=False, NetworkName=network,
                 NetworkID=chain, Fresh=False, LocalNode=True, LocalServices=True,
                 LaunchNonce="init", Version="26.0")
    state["Config"].update(Network=network, Wizard="dashboard", Address=ADDRESS, Consent=True)
    state["LocalKey"].update(State="ready", Address=KEY, PublicKey=PUBLIC_KEY)
    unlock = state["Unlock"]
    unlock.update(Automatic=True, Biometric=lang != "es", CanEnable=True)
    state["Machine"]["OS"] = "darwin" if unlock["Biometric"] else "linux"
    commands, errors = [], []

    # Клиент получает только новое состояние. Ни одну команду не отправляем в ОС.
    def route(r):
        req = r.request
        if req.url == origin + "/api/action":
            data = req.post_data_json
            commands.append(data)
            if data["Cmd"] == "unlockMode":
                unlock.update(Mode=data["Value"].split(":")[-2], Saved=False)
            elif data["Cmd"] == "forgetUnlock":
                unlock.update(Mode="manual", Saved=False, Login=False,
                              Error="", RetryDelete=False)
            elif data["Cmd"] == "autoBake":
                enabled = data["Value"] != "off"
                unlock.update(Login=enabled, CanLogin=not enabled)
            state["LaunchNonce"] = f"action{len(commands)}"
        elif req.url != origin + "/api/state":
            if req.method == "GET" and req.url.startswith(origin + "/"):
                return r.continue_()
            return r.abort()
        r.fulfill(json=state)

    page = browser.new_page(viewport={"width": 390 if lang == "ja" else 1080, "height": 704})
    page.set_default_timeout(5000)
    page.on("pageerror", lambda e: errors.append(str(e)))
    page.route("**/*", route)
    page.goto(origin)
    expect(page.locator("html")).to_have_attribute("lang", lang)
    expected = []

    def submit(button, cmd, value=""):
        expected.append(dict(Cmd=cmd, Value=value))
        with page.expect_response(origin + "/api/action"):
            button.click()
        assert commands == expected, commands

    def refresh(**fields):
        unlock.update(fields)
        page.evaluate("window.dispatchEvent(new Event('focus'))")

    def mode(panel, value):
        return panel.locator(f'.unlockModes input[value="{value}"]')

    quick = page.locator(".quickLaunch")
    quick.locator(".unlockSummary").click()
    expect(mode(quick, "manual")).to_be_checked()
    expect(page.locator('input[type="password"]')).to_have_count(0)
    expect(mode(quick, "touch")).to_have_count(int(unlock["Biometric"]))
    mode(quick, "auto").check()
    save = quick.locator(".unlockSave")
    label = save.inner_text()
    if mainnet:
        expect(save).to_be_disabled()
        quick.locator(".unlockMainnet").check()
    assert not commands
    submit(save, "unlockMode", f"{approval}:{chain}:{ADDRESS}:{KEY}:auto:init")
    expect(quick.locator(".unlockSummary")).to_have_attribute("aria-expanded", "false")
    expect(quick.locator(".quickStart")).to_be_disabled()

    page.locator('aside nav button[data-page="4"]').click()
    panel = page.locator(".unlockSettings")
    forget = panel.locator(".unlockForget")
    expect(panel.locator(".unlockLoginToggle")).to_have_count(0)
    submit(forget, "forgetUnlock")
    expect(mode(panel, "manual")).to_be_checked()
    if unlock["Biometric"]:
        mode(panel, "touch").check()
        submit(panel.locator(".unlockSave"), "unlockMode",
               f"confirmed:{chain}:{ADDRESS}:{KEY}:touch:action2")
        expect(forget).to_be_visible()
        refresh(Saved=True, CanEnable=False, Busy=True)
        expect(forget).to_be_disabled()
        refresh(Busy=False)
        submit(forget, "forgetUnlock")

    # Только запущенный бейкер с сохранённым паролем и отдельным согласием.
    login = panel.locator(".unlockLogin")
    toggle = login.locator(".unlockLoginToggle")
    boxes = login.get_by_role("checkbox")
    state["Config"].update(Login=True, Resume=True)
    state.update(Baker="running", ManagedSigner="ready", Signer="ready", DAL="ready", DALPeers=2)
    refresh(Mode="auto", Saved=True, Vote="on", CanEnable=False, CanLogin=False, Error="unavailable")
    expect(panel.get_by_role("alert")).to_be_visible()
    expect(toggle).to_have_count(0)
    refresh(CanLogin=True, Error="")
    expect(boxes).to_have_count(2 if mainnet else 1)
    expect(toggle).to_be_disabled()
    expect(login).to_contain_text(ADDRESS)
    expect(login).to_contain_text(KEY)
    assert panel.evaluate("e => e.scrollWidth <= e.clientWidth"), lang
    boxes.first.check()
    refresh(Vote="pass")
    expect(boxes.first).not_to_be_checked()
    for box in boxes.all():
        expect(box).not_to_be_checked()
        expect(toggle).to_be_disabled()
        box.check()
    nonce = state["LaunchNonce"]
    submit(toggle, "autoBake", f"{approval}:{chain}:{ADDRESS}:{KEY}:pass:{network}:{nonce}")
    expect(boxes).to_have_count(0)
    submit(toggle, "autoBake", "off")
    expect(boxes.first).not_to_be_checked()
    expect(toggle).to_be_disabled()
    expect(page.locator('input[type="password"]')).to_have_count(0)
    # При ошибке удаления остаётся только повтор, автоматический запуск недоступен.
    refresh(Mode="manual", Saved=False, CanLogin=False, RetryDelete=True, Error="delete")
    expect(panel.get_by_role("alert")).to_be_visible()
    expect(toggle).to_have_count(0)
    submit(forget, "forgetUnlock")
    expect(panel.get_by_role("alert")).to_have_count(0)
    assert commands == expected and not errors, (commands, errors)
    page.close()
    print(lang, network, "unlock, forget and login consent OK")
    return label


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
        default = initial.json()["Unlock"]
        assert default["Mode"] == "manual" and not default["Saved"] and not default["Login"]
        labels = {check(browser, origin, initial.json(), lang) for lang in ("ru", "en", "es", "ja", "fr")}
        assert len(labels) == 5 and all(labels), labels
    finally:
        proc.terminate()
        proc.wait(timeout=10)
        browser.close()
