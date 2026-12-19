"""Probe the public feed using packaged 0.2.6. Pass old and optionally new CI artifact directories."""
import hashlib
import json
import os
import platform
import plistlib
import subprocess
import sys
import tempfile
import time
import zipfile
from contextlib import contextmanager
from http.client import HTTPConnection
from pathlib import Path

if not __debug__:
    raise SystemExit("Assertions required")
mac = sys.platform == "darwin"
arch = "arm64" if platform.machine() in ("arm64", "aarch64") else "amd64"
old, new = "0.2.6", "0.2.7"
target = "Tezos-Baker-{}-macOS.zip" if mac else "tezos-baker_{}_" + arch + ".deb"
artifacts = [Path(x).resolve() for x in sys.argv[1:]]
bundle = Path("Tezos Baker.app")
program = bundle / "Contents/MacOS/tezos-baker" if mac else Path("usr/bin/tezos-baker")


def unpack(ci, version, root):
    root.mkdir()
    pkg = ci / target.format(version)
    entry = hashlib.sha256(pkg.read_bytes()).hexdigest() + "  " + pkg.name
    assert (ci / "SHA256SUMS.txt").read_text().splitlines().count(entry) == 1
    subprocess.run(["ditto", "-x", "-k", pkg, root] if mac else ["dpkg-deb", "-x", pkg, root], check=True)
    return root / program


@contextmanager
def controller(exe, version):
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
                assert v["Current"] == version and v["Daily"] and v["Download"] and v["Previews"]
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


def check_bundle():
    name = "com.apple.quarantine"
    for path in (staged, apps / bundle, apps / program):
        assert subprocess.check_output(["xattr", "-p", name, path]).strip()
    with zipfile.ZipFile(staged) as z:
        assert len(z.namelist()) == 4
        for item in z.namelist():
            assert item.startswith("Tezos Baker.app/Contents/") and ".." not in Path(item).parts
            assert (apps / item).read_bytes() == z.read(item)
    backup, = apps.glob(".Tezos-Baker-backup-*")
    for folder, version in ((backup, old), (apps, new)):
        info = plistlib.loads((folder / bundle / "Contents/Info.plist").read_bytes())
        assert info["CFBundleVersion"] == version
    assert (backup / program).read_bytes() == original
    print("macOS bundle replaced. Quarantine, installed files and 0.2.6 backup verified.")


with tempfile.TemporaryDirectory() as tmp:
    home = Path(tmp).resolve()
    apps = home / "Applications"
    profile = (home / "Library/Application Support" if mac else home) / "TezosBaker"
    profile.mkdir(mode=0o700, parents=True)
    for name, cfg in [("preferences", dict(Network="shadownet", Language="ja")),
                      ("updates", dict(Daily=True, Download=True, Previews=True, Automatic=False))]:
        file = profile / (name + ".json")
        file.write_text(json.dumps(cfg))
        file.chmod(0o600)
    exe = unpack(artifacts[0], old, apps)
    if not mac:
        assert os.environ.get("RUNNER_ENVIRONMENT") == "github-hosted"
        assert exe.read_bytes() == Path("/usr/bin/tezos-baker").read_bytes()
        exe = Path("/usr/bin/tezos-baker")
    original = exe.read_bytes()
    staged = profile / "updates" / target.format(new)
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
        assert staged.stat().st_size == v["Size"] and exe.read_bytes() == original and not v["Restart"]
        if len(artifacts) > 1:
            assert staged.read_bytes() == (artifacts[1] / staged.name).read_bytes()
        print("0.2.6 automatically downloaded", staged.name, hashlib.sha256(staged.read_bytes()).hexdigest(), flush=True)
        for delay in (0, 5, 15):
            time.sleep(delay)
            assert not v["Block"] and v["Ready"]
            v = wait(api, "updateApply", v["Nonce"])
            if v["Error"] != "network":
                break
        if mac:
            assert v["Restart"] and not v["Error"], v["Error"]
            check_bundle()
        else:
            if not v["Restart"]:
                assert v["Error"] in ("manual", "cancelled"), v["Error"]
                assert exe.read_bytes() == original
                print("No interactive polkit agent. Confirmed safe fallback:", v["Error"])
            else:
                assert not v["Error"]
                print("System installer upgraded the package.")
    if len(artifacts) > 1:
        # macOS launches only the verified CI copy. Leave the quarantine flag in place.
        clean = unpack(artifacts[1], new, home / "tested")
        if not mac:
            if not v["Restart"]:
                assert staged.read_bytes() == (artifacts[1] / staged.name).read_bytes()
                subprocess.run(["sudo", "-n", "dpkg", "--refuse-downgrade", "--install", staged], check=True)
            assert clean.read_bytes() == Path("/usr/bin/tezos-baker").read_bytes()
            clean = Path("/usr/bin/tezos-baker")
        with controller(clean, new) as api:
            v = wait(api)
            if v["Error"] == "network":
                v = wait(api, "updateCheck")
            assert not v["Error"] and not v["Latest"] and not v["Ready"], (v["Error"], v["Latest"])
        print("Tested 0.2.7 read the same language, network and update settings. No update loop.")
