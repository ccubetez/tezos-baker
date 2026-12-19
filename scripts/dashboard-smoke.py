"""Offline dashboard test against the UI embedded in the Linux package."""
from datetime import datetime, timezone
import json
import math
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
PROTOCOL = "PtUSHuaiA2pg9vB3Lruk6qkuvu55J41qxECxUuNRXj3HDFmykQy"


def check(browser, origin, state, lang):
    mainnet = lang in ("en", "ja")
    network = "mainnet" if mainnet else "shadownet"
    chain = "NetXdQprcVkpaWU" if mainnet else "NetXsqzbfFenSTS"
    level = 6359900
    cycle, position = divmod(level - 1, 8192)
    now = int(time.time())
    head = datetime.now(timezone.utc).isoformat()
    gib = 2 ** 30
    state["Config"].update(Network=network, Wizard="dashboard", Advanced=False, Address=ADDRESS,
                           Consent=True, Policy="ac", Theme="light" if mainnet else "dark")
    state["LocalKey"].update(State="ready", Address=KEY, PublicKey=PUBLIC_KEY)
    state["Node"].update(ChainID=chain, Synced=True, HeadTime=head, Protocol=PROTOCOL, Level=level, Peers=32)
    state["Metrics"].update(NetworkLevel=level, Remaining=0, NodeBytes=24 * gib, Progress=100)
    state["Machine"].update(Memory=16 * gib, Disk=150 * gib)
    state.update(NetworkName=network, NetworkID=chain, Language=lang, LanguageRequired=False,
                 LocalNode=True, LocalServices=True, Fresh=False, Task="node", Phase="ready", Version="26.0",
                 Baker="running", BakerStartLevel=level - 500, DAL="ready", DALPeers=9, Signer="ready",
                 ManagedSigner="ready", Protection="active", Battery=dict(Source="ac", Percent=100))
    state["Report"] = dict(address=ADDRESS, consensus=KEY, companion="", delegate="active", ready=True,
                           pending="", pendingCount=0, pendingCycle=0, forbidden=False, headTime=head,
                           level=level, cycle=cycle, cyclePosition=position, blocksPerCycle=8192,
                           blockDelay=6, balance="3329.99", staked="6000", power="7109.99", missed=1,
                           dalAttested=42, dalAttestable=42, evidenceLevel=level - 3, nextKind="attestation",
                           nextLevel=level + 12, nextRound=0, nextTime=now + 72)
    state["Events"] = [dict(Time=f"10:{i:02}:00", Message=f"Аттестация уровня {l} включена в блок {l + 1}")
                       for i, l in enumerate((level - 95, level - 32, level - 3), start=11)]
    resources = [dict(Time=now - i, CPU=25 + 6 * math.sin(i / 150) + 3 * math.cos(i / 60),
                      Used=int(gib * (7.5 + 0.4 * math.cos(i / 210))), Total=16 * gib)
                 for i in [*range(3600, 90, -30), *range(90, -1, -5)]]
    samples = [dict(Time=now - 3600 - i * 86400, Cycle=cycle - i - 1, Amount=200000 + (i * 13 % 7) * 40000)
               for i in range(59, -1, -1)]
    dashboard = state["Dashboard"]
    dashboard.update(Resources=resources, Rewards=[], RewardTime=0, RewardStatus="off", Updated=now,
                     Started=now - 3000, Vote="pass", Counting=False,
                     Totals=dict(cycle=cycle, level=level - 2, successful=79, assigned=80, missed=1))
    commands, errors = [], []

    # Никакие действия не передаём контроллеру, внешние запросы запрещены.
    def route(r):
        req = r.request
        if req.url == origin + "/api/action":
            data = req.post_data_json
            cmd, value = data["Cmd"], data["Value"]
            commands.append((cmd, value))
            if cmd == "dashboardMode":
                state["Config"]["Advanced"] = value == "advanced"
            elif cmd == "rewards":
                enabled = value == f"on:{network}:{ADDRESS}"
                dashboard.update(Rewards=samples if enabled else [], RewardTime=now if enabled else 0,
                                 RewardStatus="ready" if enabled else "off")
        elif req.url != origin + "/api/state":
            if req.method == "GET" and req.url.startswith(origin + "/"):
                return r.continue_()
            errors.append("Unexpected request")
            return r.abort()
        r.fulfill(json=state)

    page = browser.new_page(viewport={"width": 1280, "height": 850})
    page.set_default_timeout(5000)
    page.on("pageerror", lambda e: errors.append(str(e)))
    page.route("**/*", route)
    page.goto(origin)
    expect(page.locator("html")).to_have_attribute("lang", lang)
    simple, advanced = page.locator(".db-simple"), page.locator(".db-advanced")
    modes = page.locator(".db-mode button")
    expect(simple).to_be_visible()
    expect(modes).to_have_count(2)
    labels = tuple(modes.all_inner_texts())
    assert all(labels) and not commands
    expected = []

    def submit(button, cmd, value):
        expected.append((cmd, value))
        with page.expect_response(origin + "/api/action"):
            button.click()
        assert commands == expected, commands

    def layout(panel, mode):
        expect(panel).to_be_visible()
        for width, height in ((1024, 704), (1280, 850)):
            page.set_viewport_size({"width": width, "height": height})
            page.locator("main").evaluate("e => e.scrollTo(0, 0)")
            assert page.evaluate("document.documentElement.scrollWidth <= innerWidth + 1"), (lang, mode, width)
            for box in (page.locator("main"), panel):
                assert box.evaluate("e => e.scrollWidth <= e.clientWidth + 1"), (lang, mode, width)
            text = panel.inner_text()
            assert all(bad not in text for bad in ("NaN", "undefined", "Infinity")), text
            if directory := os.getenv("BAKER_SHOTS"):
                Path(directory).mkdir(parents=True, exist_ok=True)
                page.screenshot(path=Path(directory, f"{lang}-{mode}-{width}.png"), animations="disabled")
        panel.locator(".db-stop").click()
        expect(page.get_by_role("dialog")).to_be_visible()
        page.keyboard.press("Escape")
        expect(page.get_by_role("dialog")).to_have_count(0)
        assert commands == expected, commands

    def chart(panel, default):
        periods = panel.locator(".db-chart-period button")
        expect(periods).to_have_count(3)
        expect(periods.nth(default)).to_have_attribute("aria-pressed", "true")
        for i in (2, 0, default):
            periods.nth(i).click()
            expect(periods.nth(i)).to_have_attribute("aria-pressed", "true")
        slider = panel.get_by_role("slider")
        slider.press("Home")
        expect(slider).to_have_attribute("aria-valuenow", "1")
        expect(panel.locator(".db-chart-tip")).to_be_visible()
        slider.press("Escape")
        expect(panel.locator(".db-chart-tip")).to_have_count(0)

    rewards = simple.locator(".db-chart-reward")
    consent = rewards.locator(".db-chart-empty")
    expect(consent).to_contain_text("TzKT")
    expect(rewards.get_by_role("slider")).to_have_count(0)
    submit(consent.get_by_role("button"), "rewards", f"on:{network}:{ADDRESS}")
    expect(rewards.locator(".db-chart-amount")).to_contain_text("XTZ")
    chart(rewards, 1)
    layout(simple, "simple")
    submit(modes.last, "dashboardMode", "advanced")
    chart(advanced.locator(".db-chart-resource"), 0)
    layout(advanced, "advanced")
    page.reload()
    expect(advanced).to_be_visible()
    submit(modes.first, "dashboardMode", "simple")
    expect(simple).to_be_visible()
    submit(rewards.locator(".db-chart-source button"), "rewards", "off")
    expect(consent).to_be_visible()
    expect(rewards.get_by_role("slider")).to_have_count(0)
    # Неполные данные не превращаются в проценты и вымышленные задания.
    state["Report"].update(nextKind="none", nextLevel=0, nextTime=0, dalAttested=0, dalAttestable=0)
    dashboard.update(Totals=None, Counting=True)
    page.evaluate("window.dispatchEvent(new Event('focus'))")
    expect(simple.locator(".db-ring strong")).to_have_text("—")
    assert "0 / 0" not in simple.inner_text()
    state["Report"]["headTime"] = "2001-01-01T00:00:00Z"
    dashboard.update(Counting=False)
    page.evaluate("window.dispatchEvent(new Event('focus'))")
    expect(simple.locator(".db-mark.alert")).to_be_visible()
    state["Baker"] = "off"
    state["Config"]["WatchOnly"] = True
    page.evaluate("window.dispatchEvent(new Event('focus'))")
    expect(simple.locator(".db-mark.alert")).to_have_count(0)
    expect(simple.locator(".db-mark.good")).to_have_count(0)
    assert commands == expected and not errors, (commands, errors)
    page.close()
    print(lang, network, "both dashboards, stop cancellation and saved mode OK")
    return labels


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
        assert initial.json()["Dashboard"]["RewardStatus"] == "off"
        assert not initial.json()["Config"]["Advanced"]
        labels = {check(browser, origin, initial.json(), lang) for lang in ("ru", "en", "es", "ja", "fr")}
        assert len(labels) == 5, labels
    finally:
        proc.terminate()
        proc.wait(timeout=10)
        browser.close()
