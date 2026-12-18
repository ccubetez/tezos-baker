"""Offline Linux smoke test. Run python3 scripts/language-smoke.py /path/to/tezos-baker."""
from contextlib import contextmanager
import json
import os
from pathlib import Path
import subprocess
import sys
import tempfile
import time

from playwright.sync_api import sync_playwright, expect


@contextmanager
def launch(browser, home, locale, width):
    # Запросы контроллера к публичным RPC направляем на закрытый локальный порт.
    env = dict(PATH=os.defpath, HOME=home, XDG_CONFIG_HOME=home, LC_ALL=locale,
               HTTPS_PROXY="http://127.0.0.1:0", HTTP_PROXY="http://127.0.0.1:0")
    session = Path(home, "TezosBaker", "session.json")
    page = browser.new_page(viewport={"width": width, "height": 704})
    page.set_default_timeout(5000)
    proc = subprocess.Popen([str(Path(sys.argv[1]).resolve()), "--background"], env=env, cwd=home)
    try:
        deadline = time.monotonic() + 5
        while not session.exists():
            if proc.poll() is not None or time.monotonic() > deadline:
                raise RuntimeError("Controller did not start")
            time.sleep(0.03)
        data = json.loads(session.read_text())
        origin = f"http://127.0.0.1:{data['Port']}/"
        page.route("**/*", lambda r: r.continue_() if r.request.url.startswith(origin) else r.abort())
        try:
            page.goto(origin + "#" + data["Token"])
        except Exception:
            raise RuntimeError("Cannot open local UI") from None
        yield page
    finally:
        proc.terminate()
        proc.wait(timeout=5)
        page.close()


def welcome(page, lang):
    expect(page.locator(".wizChoices")).to_be_visible()
    expect(page.locator(".langPage")).to_have_count(0)
    expect(page.locator(".desktopLanguage select")).to_have_value(lang)
    expect(page.locator("html")).to_have_attribute("lang", lang)


def check(browser, home, initial, lang, width):
    prefs = Path(home, "TezosBaker", "preferences.json")
    with launch(browser, home, initial, width) as page:
        expect(page.locator(".langPage")).to_have_attribute("lang", initial)
        expect(page.locator(".wizChoices")).to_have_count(0)
        expect(page.get_by_role("radio")).to_have_count(5)
        page.locator(f'input[value="{lang}"]').check()
        expect(page.locator(".langPage")).to_have_attribute("lang", lang)
        boxes = [page.locator(".langForm " + s).bounding_box() for s in ("h1", "fieldset", ".langActions")]
        assert all(a["y"] + a["height"] <= b["y"] for a, b in zip(boxes, boxes[1:]))
        assert not prefs.exists()
        submit = page.locator(".langForm .primary")
        if lang == "ru":
            # Конфликт имён имитирует сбой записи даже при запуске от root.
            prefs.mkdir()
            submit.click()
            expect(page.get_by_role("alert")).to_be_visible()
            expect(page.locator(f'input[value="{lang}"]')).to_be_checked()
            prefs.rmdir()
        submit.click()
        welcome(page, lang)
        assert json.loads(prefs.read_text())["Language"] == lang
    with launch(browser, home, initial, 1080) as page:
        welcome(page, lang)
        page.locator(".desktopLanguage select").select_option(initial)
        welcome(page, initial)
        assert json.loads(prefs.read_text())["Language"] == initial
    print(lang, "OK")


with sync_playwright() as pw:
    browser = pw.chromium.launch(executable_path=os.getenv("CHROMIUM_BIN"))
    for initial, lang in zip(("ru", "en", "es", "fr", "ja"), ("en", "es", "fr", "ja", "ru")):
        with tempfile.TemporaryDirectory() as home:
            check(browser, home, initial, lang, 390 if lang == "ja" else 1080)
    browser.close()
