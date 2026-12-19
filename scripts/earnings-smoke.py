"""Offline earnings checks against the UI embedded in the desktop package."""
from contextlib import contextmanager
import json
import os
from pathlib import Path
import re
import subprocess
import sys
import tempfile
import time

from playwright.sync_api import expect, sync_playwright


ADDRESS = "tz1burnburnburnburnburnburnburjAYjjX"


@contextmanager
def controller(home):
    env = dict(PATH=os.defpath, HOME=home, XDG_CONFIG_HOME=home, TMPDIR=home, LC_ALL="en",
               HTTP_PROXY="http://127.0.0.1:0", HTTPS_PROXY="http://127.0.0.1:0")
    root = Path(home, "Library", "Application Support") if sys.platform == "darwin" else Path(home)
    session = root / "TezosBaker" / "session.json"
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


def sample(now, age):
    # Меняются и стейк, и число слотов. Самый свежий цикл содержит лишний мьютез.
    stake = 6500 if age % 2 else 6000
    own = stake * (110, 210, 120, 125, 195, 140)[age % 6]
    delegated = 147_655 + int(age == 0)
    amount = own + delegated + 12_345
    blocks = max(amount - 850_000, 0)
    return dict(Time=now - age * 86400, Cycle=975 - age, Amount=amount,
                Own=own, OwnStake=stake * 1_000_000, Edge=12_345, Delegated=delegated,
                Blocks=blocks, Attestations=amount - blocks - 120_000, DAL=115_000,
                Revelations=5_000, Attested=393 if age % 2 else 99,
                MissedAttestations=7 if age % 2 else 1, Missed=15_000 if age == 2 else 0)


def layout(page, lang, expanded=False):
    panel = page.locator(".earnings")
    for width, height in ((360, 760), (1024, 704), (1280, 850)):
        page.set_viewport_size({"width": width, "height": height})
        page.locator("main, .app").evaluate_all("els => els.forEach(e => e.scrollTop = 0)")
        for box in (page.locator("body"), page.locator("main"), panel):
            assert box.evaluate("e => e.scrollWidth <= e.clientWidth + 1"), (lang, width, box)
        text = panel.inner_text()
        assert all(x not in text for x in ("NaN", "undefined", "Infinity")), text
    if lang in ("ru", "en") and (directory := os.getenv("BAKER_SHOTS")):
        Path(directory).mkdir(parents=True, exist_ok=True)
        if expanded:
            page.get_by_test_id("earnings-detail").evaluate("e => e.scrollIntoView({block:'center'})")
        filename = f"{lang}-earnings-{'history' if expanded else 'overview'}.png"
        page.screenshot(path=Path(directory, filename), animations="disabled")


def check(browser, origin, state, lang):
    mainnet = lang in ("en", "ja")
    network = "mainnet" if mainnet else "shadownet"
    chain = "NetXdQprcVkpaWU" if mainnet else "NetXsqzbfFenSTS"
    theme = "light" if mainnet else "dark"
    now = int(time.time())
    samples = [sample(now, age) for age in range(59, -1, -1)]
    state["Config"].update(Network=network, Wizard="dashboard", Address=ADDRESS, Theme=theme)
    state.update(NetworkName=network, NetworkID=chain, Language=lang, LanguageRequired=False)
    dashboard = state["Dashboard"]
    dashboard.update(Updated=now, RewardStatus="off", RewardTime=0, Rewards=[])
    errors, commands = [], []
    static = {origin + path for path in ("/", "/main.css", "/main.js", "/logo.svg", "/favicon.ico")}

    # Сервер отдаёт только статику. Все команды, включая экспорт, перехватываем.
    def route(r):
        req = r.request
        if req.url == origin + "/api/action" and req.method == "POST":
            data = req.post_data_json
            commands.append(data)
            if data["Cmd"] == "rewards":
                enabled = data["Value"] == f"on:{network}:{ADDRESS}"
                dashboard.update(Rewards=samples if enabled else [], RewardTime=now if enabled else 0,
                                 RewardStatus="ready" if enabled else "off")
        elif req.url != origin + "/api/state" or req.method != "GET":
            if req.method == "GET" and req.url in static:
                return r.continue_()
            errors.append("Unexpected request")
            return r.abort()
        r.fulfill(json=state)

    page = browser.new_page(viewport={"width": 1280, "height": 850}, service_workers="block")
    page.set_default_timeout(6000)
    page.on("pageerror", lambda exc: errors.append(str(exc)))
    page.context.route("**/*", route)
    page.goto(origin)
    expect(page.locator("html")).to_have_attribute("lang", lang)
    expect(page.locator("html")).to_have_attribute("data-theme", theme)

    def get(name):
        return page.get_by_test_id("earnings-" + name)

    def send(name, cmd, value):
        assert not commands, commands
        with page.expect_response(origin + "/api/action"):
            get(name).click()
        assert commands == [dict(Cmd=cmd, Value=value)], (lang, commands)
        commands.clear()

    def refresh(**fields):
        dashboard.update(fields)
        with page.expect_response(origin + "/api/state"):
            page.evaluate("window.dispatchEvent(new Event('focus'))")

    def unavailable():
        expect(get("row")).to_have_count(0)
        expect(page.locator('[data-testid="earnings-export"]:visible:enabled')).to_have_count(0)

    get("nav").click()
    expect(page.locator(".earnings")).to_contain_text("TzKT")
    title = page.locator("main h1").inner_text()
    unavailable()
    send("enable", "rewards", f"on:{network}:{ADDRESS}")
    expect(page.get_by_test_id("period-30")).to_have_attribute("aria-pressed", "true")
    expect(get("total")).to_contain_text(re.compile(r"32[.,]987501\s*XTZ"))
    expect(get("yield")).to_contain_text(re.compile(r"0[.,]450*\s*%"))
    expect(get("rate")).to_contain_text(re.compile(r"98[.,]40*\s*%"))
    rows = get("row")
    expect(rows).to_have_count(8)
    expect(rows.first).to_contain_text("975")
    page.mouse.move(1, 1)
    layout(page, lang)
    split = get("split")
    before = split.inner_text()
    split.click()
    expect(split).not_to_have_text(before)
    split.click()
    expect(split).to_have_text(before)
    bars = get("bars").get_by_role("button")
    expect(bars).to_have_count(30)
    bars.last.press("Home")
    expect(bars.first).to_be_focused()
    expect(page.locator(".earn-tip")).to_contain_text("946")
    bars.first.press("ArrowRight")
    expect(bars.nth(1)).to_be_focused()
    bars.nth(1).press("Enter")
    expect(rows).to_have_count(30)
    expect(rows.nth(28)).to_be_focused()
    expect(rows.nth(28)).to_have_attribute("aria-expanded", "true")
    page.locator(".earn-more").click()
    expect(rows).to_have_count(8)
    expect(get("detail")).to_have_count(0)
    rows.first.click()
    expect(rows.first).to_have_attribute("aria-expanded", "true")
    expect(get("detail")).to_be_visible()
    layout(page, lang, expanded=True)
    rows.first.click()
    expect(rows.first).to_have_attribute("aria-expanded", "false")
    expect(get("detail")).to_be_hidden()

    # Цикл ровно на левой границе попадает только в предыдущий период.
    for days, amount in ((60, r"65[.,]975001"), (7, r"7[.,]417501")):
        period = page.get_by_test_id(f"period-{days}")
        period.click()
        expect(period).to_have_attribute("aria-pressed", "true")
        expect(get("total")).to_contain_text(re.compile(amount + r"\s*XTZ"))
        expect(rows).to_have_count(min(days, 8))
    send("export", "rewardsCSV", f"{network}:{ADDRESS}:{now}:7")
    refresh(Rewards=[dict(samples[-1], OwnStake=None, Attested=None, MissedAttestations=None, Missed=None)])
    expect(rows).to_have_count(1)
    expect(get("yield")).to_contain_text("—")
    expect(get("rate")).to_contain_text("—")
    refresh(Rewards=samples[:-7])
    expect(get("empty")).to_be_visible()
    unavailable()
    for status in ("stale", "error", "waiting", "loading"):
        refresh(RewardStatus="ready", Rewards=samples)
        expect(rows.first).to_be_visible()
        refresh(RewardStatus=status)
        unavailable()
    refresh(RewardStatus="ready")
    expect(rows.first).to_be_visible()
    send("disable", "rewards", "off")
    expect(get("enable")).to_be_visible()
    unavailable()
    assert not errors and not commands, (lang, errors, commands)
    page.close()
    print(lang, network, "Earnings consent, periods, metrics, history, CSV request and unavailable data OK")
    return title


with tempfile.TemporaryDirectory() as home, sync_playwright() as pw, controller(home) as (origin, token):
    initial = pw.request.new_context().get(origin + "/api/state", max_redirects=0,
                                           headers={"Authorization": "Bearer " + token})
    assert initial.status == 200 and initial.json()["Dashboard"]["RewardStatus"] == "off"
    browser = pw.chromium.launch(executable_path=os.getenv("CHROMIUM_BIN"))
    try:
        titles = {check(browser, origin, initial.json(), lang) for lang in ("ru", "en", "es", "fr", "ja")}
        assert len(titles) == 5 and all(titles), titles
    finally:
        browser.close()
