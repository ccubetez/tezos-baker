"""Offline payouts flow in the packaged desktop app. No requests reach Temple or TzKT."""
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
PROTOCOL = "PtUSHuaiA2pg9vB3Lruk6qkuvu55J41qxECxUuNRXj3HDFmykQy"
HASH = "oneDGhZacw99EEFaYDTtWfz5QEhUW3PPVFsHa7GShnLPuDn7gSd"
CONTRACT = "KT1RJ6PbjHpwc3M5rw5s2Nbmefwbuwbdxton"
FIRST = "tz1SVyBKjhMcQAnQFcsN6pbvwouUVbKdFGFc"
SECOND = "tz1ZP8kRWHvF8FheSsLUVJgxc8PJZaEAbde6"
SMALL = "tz1eLjmgqoqEmw9i6eVV6a7ZqRPZwQrd9CzV"


def snapshot(cycle):
    def share(address, gross):
        fee = gross * 525 // 10000
        return dict(Address=address, Delegated=gross * 1000, Gross=gross, Fee=fee,
                    Net=gross - fee, Manual=address == CONTRACT)

    rows = [share(CONTRACT, 1000000), share(FIRST, 5000000),
            share(SECOND, 3000000), share(SMALL, 10000)]
    gross = sum(x["Gross"] for x in rows)
    fee = sum(x["Fee"] for x in rows)
    split = dict(Cycle=cycle, FeeBPS=525, Rows=rows, Pool=gross+2000000,
                 Own=2000000, Gross=gross, Fee=fee, Net=gross-fee)
    due = [dict(Address=x["Address"], Amount=x["Net"], Manual=x["Manual"]) for x in rows]
    lines = [dict(Address=x["Address"], Amount=str(x["Net"])) for x in rows[1:3]]
    draft = dict(Cycle=cycle, FeeBPS=525, Total="7580000", Lines=lines,
                 Hash="", Created=0, ID="a"*64, Status="draft")
    return split, due, draft


def check(browser, origin, state, lang):
    mainnet = lang in ("en", "ja")
    network = "mainnet" if mainnet else "shadownet"
    chain = "NetXdQprcVkpaWU" if mainnet else "NetXsqzbfFenSTS"
    level = 6359900
    cycle, position = divmod(level - 1, 8192)
    head = datetime.now(timezone.utc).isoformat()
    cfg = state["Config"]
    cfg.update(Network=network, Wizard="dashboard", WatchOnly=False, Address=ADDRESS, PayoutFee="",
               Theme="light" if mainnet else "dark")
    state["Node"].update(ChainID=chain, Synced=True, HeadTime=head, Protocol=PROTOCOL, Level=level)
    state.update(NetworkName=network, NetworkID=chain, Language=lang, LanguageRequired=False,
                 Task="node", Phase="ready", Version="26.0", Baker="off", PendingAction="")
    state["Report"] = dict(address=ADDRESS, consensus=KEY, delegate="active", ready=True,
                           pending="", pendingCount=0, pendingCycle=0, forbidden=False, level=level,
                           cycle=cycle, cyclePosition=position, blocksPerCycle=8192, blockDelay=6,
                           headTime=head, balance="3329.99", staked="6000", power="7109.99",
                           minimumStake="600", minimumPower="6000", missed=0, dalAttested=42,
                           dalAttestable=42, evidenceLevel=level-3, nextKind="none")
    state["Payouts"] = p = dict(Enabled=False, Minimum="0", Start=0, Busy=False, Ready=True,
                                Problem="", Cycles=[], Due=[], Batches=[], Next=None, Pending=None)
    split, due, draft = snapshot(cycle - 1)
    commands, expected, errors = [], [], []

    # Никакие действия из теста не попадают в реальный контроллер.
    def route(r):
        req = r.request
        if req.url == origin + "/api/action":
            data = req.post_data_json
            cmd, value = data["Cmd"], data["Value"]
            commands.append((cmd, value))
            if cmd == "payoutFee":
                cfg["PayoutFee"] = value.split(":")[-1]
            elif cmd == "payoutSetup":
                p.update(Enabled=True, Minimum="500000", Start=cycle-1,
                         Cycles=[split], Due=due, Next=draft)
        elif req.url != origin + "/api/state":
            if req.method == "GET" and req.url.startswith(origin + "/"):
                return r.continue_()
            errors.append("Unexpected request")
            return r.abort()
        view = state.copy()
        if req.headers.get("x-payouts") != "1":
            view.pop("Payouts")
        r.fulfill(json=view)

    page = browser.new_page(viewport={"width": 1280, "height": 850})
    page.set_default_timeout(5000)
    page.on("pageerror", lambda e: errors.append(str(e)))
    page.route("**/*", route)
    page.goto(origin)
    expect(page.locator("html")).to_have_attribute("lang", lang)
    page.locator('aside nav button[data-page="5"]').click()
    panel = page.get_by_test_id("payouts")

    def get(name):
        return panel.get_by_test_id("payout-" + name)

    def send(button, cmd, value):
        assert commands == expected, commands
        expected.append((cmd, value))
        with page.expect_response(origin + "/api/action"):
            button.click()
        assert commands == expected, commands

    def refresh():
        with page.expect_response(origin + "/api/state"):
            page.evaluate("window.dispatchEvent(new Event('focus'))")

    def layout(mode):
        for width, height in ((1024, 704), (1280, 850)):
            page.set_viewport_size({"width": width, "height": height})
            panel.evaluate("e => e.scrollIntoView({block:'start'})")
            for box in (page.locator("main"), panel):
                assert box.evaluate("e => e.scrollWidth <= e.clientWidth+1"), (lang, mode, width)
            assert all(x not in panel.inner_text() for x in ("NaN", "undefined", "Infinity"))
            if directory := os.getenv("BAKER_SHOTS"):
                Path(directory).mkdir(parents=True, exist_ok=True)
                page.screenshot(path=Path(directory, f"{lang}-payout-{mode}-{width}.png"), animations="disabled")

    expect(get("setup")).to_be_visible()
    title = page.locator("main h1").inner_text()
    expect(get("start")).to_have_value(str(cycle - 1))
    expect(get("consent")).not_to_be_checked()
    expect(get("enable")).to_be_disabled()
    layout("setup")
    prefix = f"{network}:{ADDRESS}"
    panel.locator(".payout-fee").fill("5,25")
    send(panel.locator(".payout-save"), "payoutFee", prefix + ":5.25")
    expect(get("enable")).to_be_disabled()
    get("consent").check()
    get("start").fill(str(cycle))
    expect(get("enable")).to_be_disabled()
    get("start").fill(str(cycle - 1))
    get("min").fill("0.0000001")
    expect(get("enable")).to_be_disabled()
    get("min").fill("0.5")
    send(get("enable"), "payoutSetup", f"{prefix}:on:{cycle-1}:500000:5.25")
    expect(get("review")).to_be_visible()
    expect(panel.locator("tbody tr")).to_have_count(4)
    expect(panel.locator("tbody")).to_contain_text(CONTRACT)
    send(get("csv"), "payoutCSV", f"{prefix}:split:{cycle-1}")
    get("due").click()
    expect(panel.locator("tbody")).to_contain_text(SMALL)
    get("split").click()
    layout("cycle")

    # В пакет не попадают ни KT1, ни суммы ниже порога.
    get("review").click()
    expect(get("temple")).to_be_disabled()
    lines = panel.locator(".po-batch .po-transfers code")
    expect(lines).to_have_text([FIRST, SECOND])
    get("confirm").check()
    expect(get("temple")).to_be_enabled()
    # Изменившийся пакет требует новой проверки и нового согласия.
    draft["ID"] = "b" * 64
    refresh()
    expect(get("review")).to_have_attribute("aria-expanded", "false")
    get("review").click()
    expect(get("confirm")).not_to_be_checked()
    expect(get("temple")).to_be_disabled()
    state["Report"]["headTime"] = "2001-01-01T00:00:00Z"
    refresh()
    expect(get("confirm")).to_be_disabled()
    state["Report"]["headTime"] = head
    refresh()
    get("confirm").check()
    layout("review")
    send(get("temple"), "openTemple", "payout:" + draft["ID"])
    expect(get("temple")).to_have_count(0)

    # После потери ответа доступна проверка, повторный перевод заблокирован.
    pending = dict(draft, Status="unknown", Created=int(time.time()))
    p.update(Next=None, Pending=pending, Batches=[pending])
    state["PendingAction"] = "payout"
    refresh()
    expect(get("hash")).to_be_visible()
    expect(get("review")).to_have_count(0)
    expect(get("dismiss-start")).to_be_disabled()
    get("hash").fill("oBadHash")
    expect(get("verify")).to_be_disabled()
    get("hash").fill(HASH)
    send(get("verify"), "payoutVerify", draft["ID"] + ":" + HASH)
    pending.update(Status="submitted", Hash=HASH)
    refresh()
    expect(get("hash")).to_have_count(0)
    expect(get("dismiss-start")).to_have_count(0)
    expect(panel.locator(".po-batch")).to_contain_text(HASH)
    pending.update(Status="paid")
    p.update(Pending=None, Due=[due[0], due[-1]])
    state["PendingAction"] = ""
    refresh()
    get("history").click()
    panel.locator(".po-entry summary").click()
    expect(panel.locator(".po-entry")).to_contain_text(HASH)
    expect(get("temple")).to_have_count(0)
    layout("history")

    cfg["WatchOnly"] = True
    p.update(Next=draft, Due=due, Batches=[])
    refresh()
    expect(get("settings")).to_have_count(0)
    expect(get("review")).to_have_count(0)
    expect(get("temple")).to_have_count(0)
    expect(get("enable")).to_have_count(0)
    assert commands == expected and not errors, (commands, errors)
    page.close()
    print(lang, network, "opt-in, minimum, CSV, batch approval, recovery and watch-only OK")
    return title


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
            headers={"Authorization": "Bearer " + data["Token"], "X-Payouts": "1"})
        assert initial.status == 200 and not initial.json()["Payouts"]["Enabled"]
        labels = {check(browser, origin, initial.json(), lang) for lang in ("ru", "en", "es", "ja", "fr")}
        assert len(labels) == 5 and all(labels), labels
    finally:
        proc.terminate()
        proc.wait(timeout=10)
        browser.close()
