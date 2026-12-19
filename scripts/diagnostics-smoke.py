"""Offline diagnostic checks against a disposable controller and mock incidents."""
from contextlib import contextmanager
from copy import deepcopy
import json
import os
from pathlib import Path
import subprocess
import sys
import tempfile
import time

from playwright.sync_api import expect, sync_playwright


@contextmanager
def controller(home):
    # Запускаем только приложение. У тестового профиля нет ключей и узла.
    env = dict(PATH=os.defpath, HOME=home, XDG_CONFIG_HOME=home, LC_ALL="en", TMPDIR=home,
               HTTP_PROXY="http://127.0.0.1:0", HTTPS_PROXY="http://127.0.0.1:0")
    config = Path(home, "Library", "Application Support") if sys.platform == "darwin" else Path(home)
    session = config / "TezosBaker" / "session.json"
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
        assert proc.returncode == 0 and not session.exists()


def new_page(browser, errors):
    page = browser.new_page(viewport={"width": 1280, "height": 850}, service_workers="block")
    page.set_default_timeout(6000)
    page.on("pageerror", lambda exc: errors.append(str(exc)))
    return page


def layout(page, lang, theme, scenario):
    panel = page.get_by_test_id("diagnostic-page")
    for width, height in ((360, 760), (1024, 704), (1280, 850)):
        page.set_viewport_size({"width": width, "height": height})
        page.locator("main, .app").evaluate_all("els => els.forEach(e => e.scrollTop = 0)")
        nav = page.get_by_test_id("diagnostic-nav")
        nav.scroll_into_view_if_needed()
        expect(nav).to_be_in_viewport()
        for box in (page.locator("body"), page.locator("main"), panel):
            assert box.evaluate("e => e.scrollWidth <= e.clientWidth + 1"), (lang, theme, scenario, width, box)
        assert all(x not in panel.inner_text() for x in ("NaN", "undefined", "Infinity"))
        if directory := os.getenv("BAKER_SHOTS"):
            Path(directory).mkdir(parents=True, exist_ok=True)
            filename = f"{lang}-diagnostics-{theme}-{scenario}-{width}.png"
            page.screenshot(path=Path(directory, filename), animations="disabled")


def fresh_profile(pw, browser, origin, token):
    client = pw.request.new_context(base_url=origin, extra_http_headers={"Authorization": "Bearer " + token})

    def completed():
        deadline = time.monotonic() + 15
        while time.monotonic() < deadline:
            snapshot = client.get("/api/state").json()
            status = snapshot["Diagnostics"]
            if status["Checked"] > 0 and not status["Busy"]:
                return snapshot
            time.sleep(0.1)
        raise RuntimeError("Diagnostics did not finish")

    initial = client.get("/api/state").json()
    assert initial["LanguageRequired"] and initial["Config"]["Wizard"] == "welcome"
    for cmd, value in [("language", "en"), ("wizard", "dashboard")]:
        assert client.post("/api/action", data=dict(Cmd=cmd, Value=value)).status == 200
    before = completed()["Diagnostics"]
    ids = {item["ID"] for item in before["Items"]}
    assert {"network", "clock", "disk", "power", "octez", "rpc", "node", "dalRpc", "dalP2P",
            "dal", "delegate", "signer", "baker", "attestation"} <= ids, ids
    errors = []
    page = new_page(browser, errors)
    try:
        # Из браузера пропускаем только чтение локального состояния и повторную проверку.
        def route(r):
            req = r.request
            if req.url.startswith(origin + "/"):
                if req.method == "GET":
                    return r.continue_()
                if (req.url == origin + "/api/action" and req.method == "POST"
                        and req.post_data_json == dict(Cmd="diagnosticCheck", Value="")):
                    return r.continue_()
            errors.append("Unexpected request")
            r.abort()

        page.context.route("**/*", route)
        try:
            page.goto(origin + "#" + token)
        except Exception:
            raise RuntimeError("Cannot load local UI") from None
        get = page.get_by_test_id
        get("diagnostic-nav").click()
        expect(get("diagnostic-page")).to_be_visible()
        expect(get("diagnostic-item-octez")).to_be_visible()
        expect(get("diagnostic-scan")).to_be_enabled(timeout=15000)
        with page.expect_response(origin + "/api/action") as result:
            get("diagnostic-scan").click()
        assert result.value.status == 200
        expect(get("diagnostic-scan")).to_be_enabled(timeout=15000)
        assert not errors, errors
    finally:
        page.close()
    # Разрешение с предыдущей проверки больше не действует.
    final = completed()
    assert before["Nonce"] and before["Nonce"] != final["Diagnostics"]["Nonce"]
    refused = client.post("/api/action", data=dict(Cmd="diagnosticRepair", Value="dal:" + before["Nonce"]))
    assert refused.status == 409
    final = client.get("/api/state").json()
    assert final["Phase"] == "idle" and final["Baker"] == final["ManagedSigner"] == final["DAL"] == "off"
    client.dispose()
    print("Empty profile, automatic checks, recheck, stale repair refusal and idle services OK")
    return final


def item(name, severity="ok", code="ok", value=0, fix=""):
    return dict(ID=name, Severity=severity, Code=code, Value=value, Fix=fix)


def check(browser, origin, state, lang, mainnet):
    network = "mainnet" if mainnet else "shadownet"
    chain = "NetXdQprcVkpaWU" if mainnet else "NetXsqzbfFenSTS"
    theme = "light" if mainnet else "dark"
    now = int(time.time())
    state["Config"].update(Network=network, Wizard="dashboard", WatchOnly=False, Theme=theme, Consent=True)
    state["Machine"].update(OS="linux" if mainnet else "darwin", Arch="arm64", Disk=150 << 30)
    state["Node"].update(ChainID=chain, Synced=True, Level=6359900, Peers=32)
    state["Updates"].update(Installed="26.1", Octez="current", Updated=True)
    state.update(NetworkName=network, NetworkID=chain, Language=lang, LanguageRequired=False,
                 LocalNode=True, LocalServices=True, Fresh=False, Task="node", Phase="ready", Version="26.1",
                 Baker="off", DAL="off", Signer="unknown", ManagedSigner="off")
    sensitive = "raw-private-data-must-not-leak"
    state["Events"] = [dict(Time="12:00:00", Message=sensitive)]
    state["DALFailure"] = sensitive
    checks = [
        item("network"), item("clock"), item("disk", value=150 << 30), item("power"), item("octez"),
        item("rpc", value=18732), item("node", value=6359900), item("dalRpc", "ok", "free", 18733),
        item("dalP2P", "ok", "free", 11734 if mainnet else 11732), item("delegate"),
        item("signer", "info", "idle"), item("baker", "info", "idle"),
    ]
    broken = checks + [item("dal", "error", "stopped", 0, "dal"), item("attestation", "warning", "missDal", 3)]
    healthy = checks + [item("dal", value=6), item("attestation")]
    state["Diagnostics"] = d = dict(Busy=False, Checked=now-20, Nonce="probe-1", Items=broken, Repair="",
                                     Result="", UpdatedFrom="0.2.6", OctezUpdated=True)
    commands, errors = [], []
    deny_export = False
    static = {origin + path for path in ("/", "/main.css", "/main.js", "/logo.svg", "/favicon.ico")}

    # Ни одна команда восстановления или экспорта не должна попасть реальному контроллеру.
    def route(r):
        req = r.request
        if req.url == origin + "/api/action" and req.method == "POST":
            data = req.post_data_json
            commands.append(data)
            if data["Cmd"] == "diagnosticExport" and deny_export:
                return r.fulfill(status=409, json=dict(error=sensitive))
            if data["Cmd"] == "diagnosticCheck":
                d["Busy"] = True
            if data["Cmd"] == "diagnosticRepair":
                d.update(Repair=data["Value"].split(":")[0], Result="started", Nonce="")
        elif req.url != origin + "/api/state" or req.method != "GET":
            if req.method == "GET" and req.url in static:
                return r.continue_()
            errors.append("Unexpected request")
            return r.abort()
        r.fulfill(json=state)

    page = new_page(browser, errors)
    page.context.route("**/*", route)
    page.goto(origin)
    expect(page.locator("html")).to_have_attribute("lang", lang)
    expect(page.locator("html")).to_have_attribute("data-theme", theme)

    def get(name):
        return page.get_by_test_id("diagnostic-" + name)

    def send(name, cmd, value=""):
        assert not commands, (lang, commands)
        with page.expect_response(origin + "/api/action"):
            get(name).click()
        assert commands == [dict(Cmd=cmd, Value=value)], (lang, name, commands)
        commands.clear()

    def refresh(**fields):
        d.update(fields)
        with page.expect_response(origin + "/api/state"):
            page.evaluate("window.dispatchEvent(new Event('focus'))")

    get("banner").click()
    panel = get("page")
    expect(panel).to_be_visible()
    title = page.locator("main h1").inner_text()
    expect(get("updated")).to_contain_text(d["UpdatedFrom"])
    expect(get("issues")).to_be_visible()
    expect(get("item-dal")).to_contain_text("DAL")
    expect(get("item-attestation")).to_contain_text("3")
    expect(get("fix-dal")).to_be_enabled()
    assert sensitive not in panel.inner_text()
    layout(page, lang, theme, "issues")

    send("export", "diagnosticExport", network)
    expect(get("notice")).to_be_visible()
    saved = get("notice").inner_text()
    deny_export = True
    send("export", "diagnosticExport", network)
    expect(get("notice")).to_be_visible()
    expect(get("notice")).not_to_have_text(saved)
    assert sensitive not in panel.inner_text()
    send("scan", "diagnosticCheck")
    expect(get("scan")).to_be_disabled()
    expect(panel.locator('[data-testid^="diagnostic-fix-"]:enabled')).to_have_count(0)
    refresh(Busy=False, Nonce="probe-2", Checked=now)
    expect(get("scan")).to_be_enabled()

    # Отмена и новый результат анализа отзывают подтверждение.
    get("fix-dal").click()
    expect(get("confirm")).to_be_visible()
    expect(page.get_by_role("dialog")).to_contain_text("Mainnet" if mainnet else "Shadownet")
    page.keyboard.press("Escape")
    expect(get("confirm")).to_have_count(0)
    get("fix-dal").click()
    expect(get("confirm")).to_be_visible()
    refresh(Nonce="probe-3")
    expect(get("confirm")).to_have_count(0)
    get("fix-dal").click()
    send("confirm", "diagnosticRepair", "dal:probe-3")
    expect(get("result")).to_be_visible()
    started = get("result").inner_text()
    expect(panel.locator('[data-testid^="diagnostic-fix-"]:enabled')).to_have_count(0)
    refresh(Result="recovered", Items=healthy, Nonce="probe-4")
    expect(get("result")).not_to_have_text(started)
    expect(get("fix-dal")).to_have_count(0)
    expect(get("issues")).to_have_count(0)
    expect(get("checks")).to_be_visible()
    if lang == "ru":
        layout(page, lang, theme, "recovered")

    # При наблюдении действие недоступно даже с устаревшей подсказкой Fix.
    state["Config"]["WatchOnly"] = True
    refresh(Result="", Repair="", Items=broken, Nonce="probe-5")
    expect(get("issues")).to_be_visible()
    expect(panel.locator('[data-testid^="diagnostic-fix-"]:enabled')).to_have_count(0)
    state["Config"]["WatchOnly"] = False
    # Проверяем остальные допустимые действия и не предлагаем запуск подписи.
    for kind, code, result in (("node", "stopped", "failed"), ("power", "guard", "cancelled")):
        issue = item(kind, "error", code, 0, kind)
        nonce = "probe-" + kind
        refresh(Result="", Repair="", Nonce=nonce,
                Items=[issue, item("signer", "warning", "unavailable"), item("baker", "error", "stopped")])
        expect(get("fix-" + kind)).to_be_enabled()
        expect(panel.locator('[data-testid^="diagnostic-fix-"]')).to_have_count(1)
        get("fix-" + kind).click()
        send("confirm", "diagnosticRepair", kind + ":" + nonce)
        expect(get("result")).to_be_visible()
        pending = get("result").inner_text()
        refresh(Result=result, Nonce=nonce + "-new")
        expect(get("result")).not_to_have_text(pending)
        expect(get("scan")).to_be_enabled()
    assert not commands and not errors, (lang, commands, errors)
    page.close()
    print(lang, network, theme, "Diagnostics layout, confirmation, recovery and local export request OK")
    return title


with tempfile.TemporaryDirectory() as home, sync_playwright() as pw, controller(home) as (origin, token):
    browser = pw.chromium.launch(executable_path=os.getenv("CHROMIUM_BIN"))
    try:
        initial = fresh_profile(pw, browser, origin, token)
        for mainnet in (False, True):
            titles = {check(browser, origin, deepcopy(initial), lang, mainnet)
                      for lang in ("ru", "en", "es", "fr", "ja")}
            assert len(titles) == 5 and all(titles), titles
    finally:
        browser.close()
