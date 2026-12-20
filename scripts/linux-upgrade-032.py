"""Probe the public feed using packaged 0.3.1. Pass old and new verified release directories."""
import hashlib
import json
import os
import platform
import subprocess
import sys
import tempfile
import time
from contextlib import contextmanager
from http.client import HTTPConnection
from pathlib import Path

if not __debug__:
    raise SystemExit("Assertions required")
if sys.platform != "linux" or os.getenv("RUNNER_ENVIRONMENT") != "github-hosted" or len(sys.argv) != 3:
    raise SystemExit("Requires two verified release packages on a disposable Linux runner")
arch = "arm64" if platform.machine() in ("arm64", "aarch64") else "amd64"
old, new = "0.3.1", "0.3.2"
address = "tz1bqaaHdXY8sx6SLQUsQMuheL1SiGGvhwmF"  # Public test address only.
target = "tezos-baker_{}_" + arch + ".deb"
artifacts = [Path(x).resolve() for x in sys.argv[1:]]
program = Path("usr/bin/tezos-baker")


def unpack(ci, version, root):
    root.mkdir()
    pkg = ci / target.format(version)
    entry = hashlib.sha256(pkg.read_bytes()).hexdigest() + "  " + pkg.name
    assert (ci / "SHA256SUMS.txt").read_text().splitlines().count(entry) == 1
    subprocess.run(["dpkg-deb", "-x", pkg, root], check=True)
    return root / program


@contextmanager
def controller(exe, version, previews=True):
    session = profile / "session.json"
    assert not session.exists()
    env = dict(PATH=os.defpath, HOME=str(home), TMPDIR=str(home), XDG_CONFIG_HOME=str(home),
               HTTP_PROXY="http://127.0.0.1:1", HTTPS_PROXY="http://127.0.0.1:1",
               NO_PROXY="api.github.com,github.com,release-assets.githubusercontent.com,objects.githubusercontent.com")
    with subprocess.Popen([exe, "--background"], cwd=home, env=env) as proc:
        try:
            end = time.monotonic() + 20
            while not session.exists():
                assert proc.poll() is None and time.monotonic() < end, "Startup failed"
                time.sleep(0.1)
            auth = json.loads(session.read_text())

            def call(cmd="", value=""):
                conn = HTTPConnection("127.0.0.1", auth["Port"], timeout=10)
                try:
                    body = json.dumps(dict(Cmd=cmd, Value=value)) if cmd else None
                    conn.request("POST" if cmd else "GET", "/api/action" if cmd else "/api/state", body,
                                 {"Authorization": "Bearer " + auth["Token"], "Content-Type": "application/json"})
                    r = conn.getresponse()
                    assert r.status == 200, (cmd, r.status)
                    s = json.load(r)
                finally:
                    conn.close()
                assert s["Phase"] == "idle" and s["Baker"] == s["DAL"] == "off"
                assert s["Language"] == "ja" and s["Config"]["Network"] == "shadownet"
                v = s["Updates"]
                assert v["Current"] == version and v["Daily"] and v["Download"] and v["Previews"] == previews
                assert not v["Automatic"]
                assert not s["Watchdog"]["Armed"] and not s["Wallet"]["Busy"]
                if previews:
                    cfg = s["Config"]
                    assert cfg["Theme"] == "light" and cfg["Address"] == address and cfg["PayoutFee"] == "5.25"
                    assert s["Watchdog"]["Enabled"]
                if version == new:
                    center = s["Center"]
                    assert center["Scope"] and not center["Native"] and not center["Problem"] and not center["PayoutAt"]
                else:
                    assert "Center" not in s
                return v

            call()
            yield call
        finally:
            proc.terminate()
            try:
                proc.wait(timeout=15)
            except subprocess.TimeoutExpired:
                proc.kill()
                raise
            assert proc.returncode == 0 and not session.exists(), "Shutdown failed"


def wait(call, cmd="", value=""):
    v = call(cmd, value)
    end = time.monotonic() + 120
    while v["Task"] or (not v["Checked"] and not v["Error"]):
        assert time.monotonic() < end, "Updater timeout"
        time.sleep(0.3)
        v = call()
    return v


def check_stable_and_prepare(exe):
    # The first profile uses the default release channel, with daily downloads enabled.
    with controller(exe, old, previews=False) as api:
        v = wait(api)
        if v["Error"] == "network":
            v = wait(api, "updateCheck")
        assert v["Checked"] and not v["Error"] and not v["Preview"] and not v["Latest"] and not v["Ready"]
        assert not staged.exists()
        print("Stable channel did not offer the preview.")
        api("theme", "light")
        api("watchdog", "shadownet:on")
        api("address", address)
        api("payoutFee", "shadownet:" + address + ":5.25")
    settings = profile / "updates.json"
    cfg = json.loads(settings.read_text())
    assert cfg["Daily"] and cfg["Download"] and not cfg["Previews"] and not cfg["Automatic"]
    cfg["Previews"] = True
    settings.write_text(json.dumps(cfg))
    settings.chmod(0o600)


with tempfile.TemporaryDirectory() as tmp:
    home = Path(tmp).resolve()
    apps = home / "Applications"
    profile = home / "TezosBaker"
    profile.mkdir(mode=0o700, parents=True)
    for name, cfg in [("preferences", dict(Network="shadownet", Language="ja")),
                      ("updates", dict(Daily=True, Download=True, Previews=False, Automatic=False))]:
        file = profile / (name + ".json")
        file.write_text(json.dumps(cfg))
        file.chmod(0o600)
    exe = unpack(artifacts[0], old, apps)
    installed = Path("/usr/bin/tezos-baker")
    expected = {"amd64": "a4ca4ae6d4926a88411ff78363cef0ca602ca19840516a5595b558e4d9ef86a7",
                "arm64": "04c74e4439f53e24d0a17a89c991ab5e3f6e2bc119ba12eb65145c8e7ff282cf"}
    assert hashlib.sha256(exe.read_bytes()).hexdigest() == expected[arch]
    assert exe.read_bytes() == installed.read_bytes()
    exe = installed
    original = exe.read_bytes()
    staged = profile / "updates" / target.format(new)
    check_stable_and_prepare(exe)
    with controller(exe, old) as api:
        # The startup scheduler makes the first request. Never issue updateFetch.
        v = wait(api)
        for delay in (5, 15, 30, 45):
            if v["Error"] != "network" and (v["Error"] or v["Latest"]):
                break
            print("Waiting for public release feed", v["Error"] or "not visible", flush=True)
            time.sleep(delay)
            v = wait(api, "updateCheck")
        assert not v["Error"] and v["Preview"] and v["Latest"] == new and v["Ready"], (v["Error"], v["Latest"])
        assert staged.stat().st_size == v["Size"] == v["Total"] == v["Done"] > 0 and exe.read_bytes() == original and not v["Restart"]
        assert staged.read_bytes() == (artifacts[1] / staged.name).read_bytes()
        print("0.3.1 automatically downloaded", staged.name, hashlib.sha256(staged.read_bytes()).hexdigest(), flush=True)
        for delay in (0, 5, 15):
            time.sleep(delay)
            assert not v["Block"] and v["Ready"]
            v = wait(api, "updateApply", v["Nonce"])
            if v["Error"] != "network":
                break
        if not v["Restart"]:
            assert v["Error"] in ("manual", "cancelled"), v["Error"]
            assert exe.read_bytes() == original
            print("No interactive polkit agent. Confirmed safe fallback:", v["Error"])
        else:
            assert not v["Error"]
            print("System installer upgraded the package.")
    clean = unpack(artifacts[1], new, home / "tested")
    if not v["Restart"]:
        assert staged.read_bytes() == (artifacts[1] / staged.name).read_bytes()
        subprocess.run(["sudo", "-n", "dpkg", "--refuse-downgrade", "--install", staged], check=True)
        print("Installed the verified downloaded package with dpkg.")
    assert clean.read_bytes() == installed.read_bytes()
    with controller(installed, new) as api:
        v = wait(api)
        if v["Error"] == "network":
            v = wait(api, "updateCheck")
        assert not v["Error"] and not v["Latest"] and not v["Ready"], (v["Error"], v["Latest"])
    print("0.3.2 retained the profile. Events present. Native alerts off. No update loop.")
