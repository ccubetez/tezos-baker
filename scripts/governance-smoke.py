"""Check the packaged Governance page with simulated periods. No wallet or remote RPC."""
from datetime import datetime, timezone
import os
from pathlib import Path
import re
import runpy
import tempfile

from playwright.sync_api import expect, sync_playwright


# Все запросы к локальному процессу используют отдельный временный профиль.
controller = runpy.run_path(str(Path(__file__).with_name("delegators-smoke.py")))["controller"]
BAKER = "tz1TnEtqDV9mZyts2pfMy6Jw1BTPs4LMjL8M"
PROTOCOL = "PtUSHuaiA2pg9vB3Lruk6qkuvu55J41qxECxUuNRXj3HDFmykQy"
BRANCH = "BMAru942aF3wWfbeLLWJ4DqLKXJh3JsjQ6WShU1PsoXTKPiUQcn"
PROPOSAL = "PtHEaG2dGsvnusvLntRkyqELG7GgrecvAoAcaQn6GV7TLcd9njk"
SECOND = "PsRCg2PuNp2J6yAmLGU9ypNk3kqEPArtZAd21LbvWemap6pGTfH"
OPERATION = "oneDGhZacw99EEFaYDTtWfz5QEhUW3PPVFsHa7GShnLPuDn7gSd"
LEVEL = 6_359_900


def period(phase, number):
    proposals = phase == "proposal"
    ballot = phase in ("exploration", "promotion")
    return dict(Branch=BRANCH, Protocol=PROTOCOL, Address=BAKER, Phase=phase, Model="full",
                Proposal="" if proposals else PROPOSAL, Ballot="", HeadTime="", Power="12345678901",
                Total="100000000000000", Yea="40000000000000" if ballot else "",
                Nay="10000000000000" if ballot else "", Pass="12000000000000" if ballot else "",
                Level=LEVEL, Period=number, Position=53042, Remaining=61645, MaxTTL=120,
                BlockDelay=6, Quorum=5175, MinProposalQuorum=500, ProposalsLeft=19 if proposals else -1,
                Proposals=[dict(Hash=PROPOSAL, Power="12345670000000"),
                           dict(Hash=SECOND, Power="2000000000000")] if proposals else [],
                Supported=[SECOND] if proposals else [])


def layout(page, lang, name, panel):
    expect(panel).to_be_visible()
    for width, height in ((390, 844), (1024, 704), (1440, 1000)):
        page.set_viewport_size({"width": width, "height": height})
        page.locator("main, .app").evaluate_all("els => els.forEach(e => e.scrollTop = 0)")
        for box in (page.locator("body"), page.locator("main"), panel):
            assert box.evaluate("e => e.scrollWidth <= e.clientWidth + 1"), (lang, width, name, box)
        body = panel.inner_text()
        assert all(x not in body for x in ("NaN", "undefined", "Infinity", "Invalid Date")), body
    if lang in ("ru", "en") and (folder := os.getenv("BAKER_SHOTS")):
        Path(folder).mkdir(parents=True, exist_ok=True)
        page.mouse.move(1, 1)
        page.screenshot(path=Path(folder, f"{lang}-governance-{name}.png"), animations="disabled")


def check(browser, origin, state, lang):
    mainnet = lang in ("en", "ja")
    network = "mainnet" if mainnet else "shadownet"
    chain = "NetXdQprcVkpaWU" if mainnet else "NetXsqzbfFenSTS"
    theme = "light" if mainnet else "dark"
    state["Config"].update(Network=network, Wizard="dashboard", Address=BAKER, Theme=theme)
    state["Node"].update(ChainID=chain, Protocol=PROTOCOL, Synced=True, Level=LEVEL)
    state.update(NetworkName=network, NetworkID=chain, Language=lang, LanguageRequired=False,
                 Task="node", Phase="ready", Version="26.1", Baker="off", PendingAction="")
    state["Report"] = dict(address=BAKER, consensus=BAKER, delegate="active", ready=True, forbidden=False,
                           pending="", pendingCount=0, pendingCycle=0, level=LEVEL, cycle=776,
                           cyclePosition=8000, blocksPerCycle=8192, blockDelay=6, balance="100",
                           staked="6000", power="7109", minimumStake="600", minimumPower="6000",
                           missed=0, dalAttested=42, dalAttestable=42, evidenceLevel=LEVEL-3, nextKind="none")
    view = dict(Status="ready", Data=period("proposal", 41), CanVote=True, Busy=False,
                Pending=None, Problem="")
    errors, commands, requests = [], [], []
    static = {origin + path for path in ("/", "/main.css", "/main.js", "/logo.svg", "/favicon.ico")}

    # Все команды остаются в тесте. В частности, openTemple не покидает перехватчик.
    def route(r):
        req = r.request
        governance = req.headers.get("x-governance") == "1"
        if req.url == origin + "/api/action" and req.method == "POST":
            if not governance:
                errors.append("Missing X-Governance on action")
            commands.append(req.post_data_json)
        elif req.url == origin + "/api/state" and req.method == "GET":
            requests.append(governance)
        elif req.method == "GET" and req.url in static:
            return r.continue_()
        else:
            errors.append("Unexpected request")
            return r.abort()
        now = datetime.now(timezone.utc).isoformat()
        state["Report"]["headTime"] = state["Node"]["HeadTime"] = now
        if view["Data"]:
            view["Data"]["HeadTime"] = now
        response = state.copy()
        if governance:
            response["Governance"] = view
        r.fulfill(json=response)

    page = browser.new_page(viewport={"width": 1280, "height": 850}, service_workers="block")
    page.set_default_timeout(6000)
    page.on("pageerror", lambda exc: errors.append(str(exc)))
    page.context.route("**/*", route)
    page.goto(origin)
    expect(page.locator("html")).to_have_attribute("lang", lang)
    expect(page.locator("html")).to_have_attribute("data-theme", theme)

    def get(name):
        return page.get_by_test_id("governance-" + name)

    def send(button, cmd, value=""):
        assert not commands, (lang, commands)
        with page.expect_response(origin + "/api/action"):
            get(button).click()
        assert commands == [dict(Cmd=cmd, Value=value)], (lang, commands)
        commands.clear()

    def update(**fields):
        view.update(fields)
        with page.expect_response(lambda r: r.url == origin + "/api/state" and
                                  r.request.headers.get("x-governance") == "1"):
            page.evaluate("window.dispatchEvent(new Event('focus'))")
        page.evaluate("new Promise(done => requestAnimationFrame(() => requestAnimationFrame(done)))")

    def blocked(*names):
        for name in names:
            expect(page.locator(f'[data-testid="governance-{name}"]:enabled')).to_have_count(0)
        assert not commands, (lang, commands)

    profile = f"{network}:{BAKER}"
    assert requests and not any(requests)
    get("nav").click()
    expect(get("phase")).to_be_visible()
    expect(get("steps").locator("li")).to_have_count(5)
    expect(get("remaining")).to_be_visible()
    expect(get("power")).to_be_visible()
    title = page.locator("main h1").inner_text()
    expect(get("proposal")).to_have_count(2)
    expect(get("support")).to_have_count(1)
    layout(page, lang, "proposals", get("page"))
    send("refresh", "governanceRefresh")
    update(Data=dict(period("proposal", 41), Proposals=[], Supported=[], ProposalsLeft=20))
    expect(get("proposal")).to_have_count(0)
    blocked("support", "confirm")
    update(Data=period("proposal", 41))
    get("support").click()
    expect(get("dialog")).to_contain_text(PROPOSAL)
    expect(get("dialog")).to_contain_text(BAKER)
    expect(get("dialog")).to_contain_text(network.capitalize())
    get("cancel").click()
    expect(get("dialog")).to_be_hidden()
    get("support").click()
    send("confirm", "openTemple", f"governance:{profile}:41:proposal:{PROPOSAL}:support")
    update(Data=dict(period("proposal", 41), Supported=[PROPOSAL, SECOND], ProposalsLeft=18))
    blocked("support", "confirm")

    # Pass входит в явку, но не в долю голосов за предложение.
    update(Data=period("exploration", 42))
    expect(get("participation")).to_contain_text(re.compile(r"62([.,]0+)?\s*%"))
    expect(get("approval")).to_contain_text(re.compile(r"80([.,]0+)?\s*%"))
    blocked("review", "confirm")
    layout(page, lang, "ballot", get("page"))
    get("nay").click()
    get("review").click()
    expect(get("dialog")).to_contain_text(PROPOSAL)
    layout(page, lang, "review", get("dialog"))
    # Смена периода во время просмотра лишает старое окно права на подпись.
    update(Data=period("cooldown", 43), CanVote=False)
    blocked("confirm", "yay", "nay", "pass", "support")
    if get("dialog").is_visible():
        get("cancel").click()

    data = period("promotion", 44)
    update(Data=data, CanVote=True)
    blocked("review")
    choice = dict(ru="yay", en="pass", es="nay", fr="pass", ja="yay")[lang]
    for candidate in ("yay", "nay", "pass"):
        expect(get(candidate)).to_have_attribute("aria-pressed", "false")
    get(choice).click()
    expect(get(choice)).to_have_attribute("aria-pressed", "true")
    get("review").click()
    expect(get("dialog")).to_contain_text(PROPOSAL)
    expect(get("dialog")).to_contain_text(get(choice).inner_text())
    expect(get("dialog")).to_contain_text(network.capitalize())
    send("confirm", "openTemple", f"governance:{profile}:44:promotion:{PROPOSAL}:{choice}")
    pending = dict(Period=44, Phase="promotion", Proposal=PROPOSAL, Choice=choice,
                   Status="submitted", Hash=OPERATION, CanReset=False)
    update(CanVote=False, Problem="pending", Pending=dict(pending, Hash="", Status="review"))
    expect(get("operation")).to_contain_text(PROPOSAL)
    blocked("review", "confirm", "reset")
    update(CanVote=False, Problem="pending", Pending=pending)
    expect(get("operation")).to_contain_text(OPERATION)
    blocked("review", "confirm", "reset")
    update(Pending=dict(pending, Status="unknown", CanReset=True))
    get("reset").click()
    expect(get("dialog")).to_contain_text(OPERATION)
    send("confirm", "governanceReset", f"{profile}:44:{OPERATION}")
    update(Pending=dict(pending, Status="confirmed"), Problem="", Data=dict(data, Ballot=choice))
    expect(get("operation")).to_contain_text(OPERATION)
    blocked("review", "confirm", "reset")
    update(Pending=None, Data=period("adoption", 45))
    blocked("review", "yay", "nay", "pass", "support")

    # Смена профиля или потеря синхронизации блокируют даже устаревшее разрешение сервера.
    state["Config"]["WatchOnly"] = True
    update(Data=data, CanVote=True)
    blocked("support", "review", "confirm", "yay", "nay", "pass")
    state["Config"]["WatchOnly"] = False
    state["Node"]["Synced"] = False
    update()
    blocked("review", "confirm", "yay", "nay", "pass")
    state["Node"]["Synced"] = True
    update(Problem="closing", Data=dict(data, Remaining=1), CanVote=False)
    blocked("review", "confirm", "yay", "nay", "pass")
    update(Problem="ineligible", Data=dict(data, Power="0"))
    blocked("review", "confirm", "yay", "nay", "pass")
    update(Problem="unsupported", Data=dict(data, Model="compact", Protocol=SECOND))
    expect(get("steps").locator("li")).to_have_count(3)
    blocked("review", "confirm", "yay", "nay", "pass")
    update(Status="stale", Problem="", Data=data)
    blocked("review", "confirm", "yay", "nay", "pass")
    for mode in ("error", "waiting", "loading"):
        update(Status=mode, Data=None, Busy=mode == "loading")
        blocked("review", "confirm", "support")
    with page.expect_response(lambda r: r.url == origin + "/api/state" and
                              "x-governance" not in r.request.headers):
        page.locator('aside nav button[data-page="0"]').click()
    expect(get("page")).to_be_hidden()
    assert not errors and not commands, (lang, errors, commands)
    page.close()
    print(lang, network, "Governance proposals, ballots, review, guards, status and layout OK")
    return title


if __name__ == "__main__":
    with tempfile.TemporaryDirectory() as home, sync_playwright() as pw, controller(home) as (origin, token):
        api = pw.request.new_context(extra_http_headers={"Authorization": "Bearer " + token})
        initial = api.get(origin + "/api/state", max_redirects=0)
        assert initial.status == 200 and not initial.json().get("Governance")
        details = api.get(origin + "/api/state", max_redirects=0, headers={"X-Governance": "1"})
        assert details.status == 200
        empty = details.json()["Governance"]
        assert empty["Status"] == "waiting" and not empty["CanVote"] and not empty.get("Data")
        browser = pw.chromium.launch(executable_path=os.getenv("CHROMIUM_BIN"))
        try:
            titles = {check(browser, origin, initial.json(), lang) for lang in ("ru", "en", "es", "fr", "ja")}
            assert len(titles) == 5 and all(titles), titles
        finally:
            browser.close()
