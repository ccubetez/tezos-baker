"""Offline checks for staking policy in the packaged desktop UI."""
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
PUBLIC_KEY = "edpktfYsKU8VnfSYBFmLa99mxsLtjwZsmv52KsQn4tscpyYxJWA91m"
PROTOCOL = "PtUSHuaiA2pg9vB3Lruk6qkuvu55J41qxECxUuNRXj3HDFmykQy"


def check(browser, origin, state, lang):
    mainnet = lang in ("en", "ja")
    network = "mainnet" if mainnet else "shadownet"
    chain = "NetXdQprcVkpaWU" if mainnet else "NetXsqzbfFenSTS"
    level = 6359900
    cycle, position = divmod(level - 1, 8192)
    head = datetime.now(timezone.utc).isoformat()
    policy = dict(Limit=2500000, Edge=100000000, MaxLimit=9000000, Delay=5, Pending=[],
                  External="1500000000", Delegated="1000000000", Stakers=3, Delegators=4)
    cfg = state["Config"]
    cfg.update(Network=network, Wizard="dashboard", Advanced=True, WatchOnly=False, Address=ADDRESS, PayoutFee="",
               Consent=True, Policy="ac", Theme="light" if mainnet else "dark")
    state["LocalKey"].update(State="ready", Address=KEY, PublicKey=PUBLIC_KEY)
    state["Node"].update(ChainID=chain, Synced=True, HeadTime=head, Protocol=PROTOCOL, Level=level, Peers=32)
    state.update(NetworkName=network, NetworkID=chain, Language=lang, LanguageRequired=False,
                 LocalNode=True, LocalServices=True, Fresh=False, Task="node", Phase="ready", Version="26.0",
                 Baker="running", BakerStartLevel=level - 500, DAL="ready", DALPeers=9, Signer="ready",
                 ManagedSigner="ready", Protection="active", Battery=dict(Source="ac", Percent=100))
    report = dict(address=ADDRESS, consensus=KEY, companion="", delegate="active", ready=True, policy=policy,
                  pending="", pendingCount=0, pendingCycle=0, forbidden=False, headTime=head, level=level,
                  cycle=cycle, cyclePosition=position, blocksPerCycle=8192, blockDelay=6, balance="3329.99",
                  staked="6000", power="7109.99", minimumStake="600", minimumPower="6000", missed=1,
                  dalAttested=42, dalAttestable=42, evidenceLevel=level - 3, nextKind="none")
    state["Report"] = report
    state["Dashboard"].update(Updated=int(time.time()), Started=int(time.time()) - 3000, Vote="pass")
    state["Dashboard"].update(RewardStatus="ready", RewardTime=int(time.time()),
        Rewards=[dict(Time=int(time.time()) - 100, Cycle=cycle-1, Amount=3270000,
                      Own=2000000, Edge=770000, Delegated=500000)])
    commands, expected, errors = [], [], []

    # Перехватываем все действия. Кошелёк и реальный RPC не вызываются.
    def route(r):
        req = r.request
        if req.url == origin + "/api/action":
            data = req.post_data_json
            cmd, value = data["Cmd"], data["Value"]
            commands.append((cmd, value))
            if cmd == "payoutFee":
                cfg["PayoutFee"] = value.split(":")[-1]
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
    overview = page.locator(".db-advanced .policy-overview")
    expect(overview).to_be_visible()
    assert all(bad not in overview.inner_text() for bad in ("NaN", "undefined", "Infinity"))
    expect(overview.locator(".policy-rewards dd")).to_have_count(3)
    assert [v.replace(",", ".") for v in overview.locator(".policy-rewards dd").all_inner_texts()] == [
        "2 XTZ", "0.77 XTZ", "0.5 XTZ"]
    assert overview.locator("dd").nth(1).inner_text() == "3"
    assert overview.locator("dd").nth(3).inner_text() == "4"
    if directory := os.getenv("BAKER_SHOTS"):
        Path(directory).mkdir(parents=True, exist_ok=True)
        overview.screenshot(path=Path(directory, f"{lang}-overview.png"), animations="disabled")
    assert not commands
    page.locator('aside nav button[data-page="2"]').click()
    panel = page.locator(".stakingPolicy")
    edit = panel.locator(".policyEdit")
    edge = panel.locator(".policyEdge")
    limit = panel.locator(".policyLimit")
    review = panel.locator(".policyReview")
    expect(panel.locator(".policySummary")).to_be_visible()
    expect(edit).to_be_enabled()
    label = panel.inner_text()

    def submit(button, cmd, value):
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
                assert box.evaluate("e => e.scrollWidth <= e.clientWidth + 1"), (lang, mode, width)
            assert all(bad not in panel.inner_text() for bad in ("NaN", "undefined", "Infinity"))
            if directory := os.getenv("BAKER_SHOTS"):
                Path(directory).mkdir(parents=True, exist_ok=True)
                page.screenshot(path=Path(directory, f"{lang}-policy-{mode}-{width}.png"), animations="disabled")

    # Локальная комиссия ничего не подписывает.
    fee, save = page.locator(".payout-fee"), page.locator(".payout-save")
    fee.fill("101")
    expect(save).to_be_disabled()
    fee.fill("5.25")
    submit(save, "payoutFee", f"{network}:{ADDRESS}:5.25")
    edit.click()
    expect(review).to_be_disabled()
    panel.locator(".policyPrivate").click()
    expect(review).to_be_enabled()
    panel.locator(".policyCancel").click()
    expect(edit).to_be_enabled()
    assert commands == expected

    # Оба десятичных разделителя, точная передача целых значений в контроллер.
    edit.click()
    edge.fill("100.01")
    expect(review).to_be_disabled()
    edge.fill("10,25" if lang in ("ru", "es", "fr") else "10.25")
    limit.fill("9.01")
    expect(review).to_be_disabled()
    limit.fill("3.125")
    expect(review).to_be_enabled()
    layout("editor")
    prefix = f"policy:{network}:{ADDRESS}:2500000:100000000:9000000:5"
    submit(review, "openTemple", prefix + ":3125000:102500000")
    state["PendingAction"] = "policy"
    refresh()
    recover = panel.locator(".policyRecover")
    expect(recover).to_be_visible()
    submit(recover, "openTemple", "policy")
    state["PendingAction"] = ""
    policy["Pending"] = [dict(Cycle=cycle + 6, Limit=3125000, Edge=102500000)]
    refresh()
    expect(panel.locator(".policyPending")).to_be_visible()
    expect(panel.locator(".policyEdit:enabled")).to_have_count(0)
    layout("pending")

    # При открытии приёма средств комиссия и лимит требуют явного ввода.
    policy.update(Pending=[], Limit=0, Edge=1000000000, External="0", Stakers=0)
    refresh()
    edit.click()
    panel.locator(".policyPublic").click()
    expect(review).to_be_disabled()
    edge.fill("0")
    limit.fill("1")
    expect(review).to_be_enabled()
    panel.locator(".policyCancel").click()

    # Между запретами восстанавливаем активное состояние, чтобы проверить каждый отдельно.
    for obj, field, invalid in ((report, "headTime", "2001-01-01T00:00:00Z"),
                                (state["Node"], "Protocol", ""),
                                (report, "policy", None),
                                (cfg, "WatchOnly", True)):
        expect(edit).to_be_enabled()
        original = obj[field]
        obj[field] = invalid
        refresh()
        expect(page.locator(".policyEdit:enabled, .policyReview:enabled")).to_have_count(0)
        if field == "WatchOnly":
            expect(page.locator(".payout-fee:enabled, .payout-save:enabled")).to_have_count(0)
        obj[field] = original
        refresh()
    expect(edit).to_be_enabled()
    # Настройка в мастере необязательна и сама не открывает Temple.
    state.update(Baker="off", DAL="off", Signer="off", ManagedSigner="off")
    cfg.update(Wizard="new")
    state["LocalKey"].update(State="none", Address="", PublicKey="")
    refresh()
    details = page.locator(".policyCompact .policyDetails")
    expect(details).to_have_attribute("aria-expanded", "false")
    details.click()
    expect(page.locator(".policyCompact .policyEdit")).to_be_enabled()
    details.click()
    expect(details).to_have_attribute("aria-expanded", "false")
    assert commands == expected and not errors, (commands, errors)
    page.close()
    print(lang, network, "policy preview, validation, recovery, pending, local fee and read-only checks OK")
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
        assert initial.status == 200 and not initial.json()["Config"].get("PayoutFee")
        labels = {check(browser, origin, initial.json(), lang) for lang in ("ru", "en", "es", "ja", "fr")}
        assert len(labels) == 5 and all(labels), labels
    finally:
        proc.terminate()
        proc.wait(timeout=10)
        browser.close()
