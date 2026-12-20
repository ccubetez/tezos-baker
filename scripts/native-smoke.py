"""Run python3 scripts/native-smoke.py /path/to/tezos-baker on macOS or Linux."""
from http.client import HTTPConnection
import json
import os
from pathlib import Path
import subprocess
import sys
import tempfile
import time


def check(proc, session):
    deadline = time.monotonic() + 15
    while not session.exists():
        if proc.poll() is not None or time.monotonic() > deadline:
            raise SystemExit("Local controller did not start")
        time.sleep(0.05)

    # Обращаемся напрямую к локальному процессу без прокси и перенаправлений.
    data = json.loads(session.read_text())
    conn = HTTPConnection("127.0.0.1", int(data["Port"]), timeout=5)
    try:
        conn.request("GET", "/api/state", headers={"Authorization": "Bearer " + data["Token"]})
        response = conn.getresponse()
        if response.status != 200:
            raise SystemExit(f"State request returned HTTP {response.status}")
        state = json.load(response)
    finally:
        conn.close()
    if state["Config"]["Wizard"] != "welcome" or state["LanguageRequired"] is not True:
        raise SystemExit("Expected the first-run language picker")
    version = json.loads((Path(__file__).resolve().parents[1] / "package.json").read_text())["version"]
    if state["Updates"]["Current"] != version or state["Updates"]["Previews"]:
        raise SystemExit("Wrong embedded application version or default update channel")
    if state["NetworkName"] != "shadownet" or state["Ledger"]["Selected"]:
        raise SystemExit("Expected Shadownet without an assigned hardware signer")
    if state["Phase"] != "idle" or any(state[key] != "off" for key in ("Baker", "DAL", "ManagedSigner")):
        raise SystemExit("Expected an idle controller")


with tempfile.TemporaryDirectory() as home:
    config = Path(home, "Library", "Application Support") if sys.platform == "darwin" else Path(home)
    session = config / "TezosBaker" / "session.json"
    # Запросы к публичным RPC направляем на закрытый порт на этой же машине.
    env = dict(PATH=os.defpath, HOME=home, XDG_CONFIG_HOME=home, TMPDIR=home,
               HTTP_PROXY="http://127.0.0.1:0", HTTPS_PROXY="http://127.0.0.1:0")
    with subprocess.Popen([str(Path(sys.argv[1]).resolve()), "--background"], env=env, cwd=home) as proc:
        try:
            check(proc, session)
        finally:
            proc.terminate()
            try:
                proc.wait(timeout=10)
            except subprocess.TimeoutExpired:
                proc.kill()
                raise SystemExit("Controller shutdown timed out")
        if proc.returncode != 0 or session.exists():
            raise SystemExit("Controller did not shut down cleanly")
    print("Native controller startup, first-run state and shutdown OK")
