"""Probe the real 0.3.1 updater with two verified release directories on a disposable Mac."""
import errno
import hashlib
import json
import os
import platform
import plistlib
import signal
import subprocess
import sys
import tempfile
import time
import zipfile
from contextlib import contextmanager
from http.client import HTTPConnection
from pathlib import Path

if not __debug__ or sys.platform != "darwin" or os.getenv("RUNNER_ENVIRONMENT") != "github-hosted" or len(sys.argv) != 3:
    raise SystemExit("Run python3 mac-upgrade-032.py old new on a macOS runner")

old, new = "0.3.1", "0.3.2"
address = "tz1bqaaHdXY8sx6SLQUsQMuheL1SiGGvhwmF"  # Public test address only.
bundle = Path("Tezos Baker.app")
program = bundle / "Contents/MacOS/tezos-baker"
original_program = "46479f50f1ac86455dfd8fe92ed965675ebfc55b0f1e114c3cb293f992a2d221"


def digest(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()


def package(folder, version):
    ci = Path(folder).resolve()
    pkg = ci / f"Tezos-Baker-{version}-macOS.zip"
    checksum = digest(pkg)
    entry = checksum + "  " + pkg.name
    assert (ci / "SHA256SUMS.txt").read_text().splitlines().count(entry) == 1
    if version == old:
        with zipfile.ZipFile(pkg) as z:
            assert hashlib.sha256(z.read(str(program))).hexdigest() == original_program
    print("Verified", pkg.name, checksum, flush=True)
    return pkg


def unpack(pkg, root):
    root.mkdir()
    subprocess.run(["/usr/bin/ditto", "-x", "-k", pkg, root], check=True)
    return root / program


class LaunchRejected(Exception):
    pass


@contextmanager
def controller(exe, version, previews=True):
    session = profile / "session.json"
    assert not session.exists()
    env = dict(PATH=os.defpath, HOME=str(home), TMPDIR=str(home), XDG_CONFIG_HOME=str(home),
               HTTP_PROXY="http://127.0.0.1:1", HTTPS_PROXY="http://127.0.0.1:1",
               NO_PROXY="api.github.com,github.com,release-assets.githubusercontent.com,objects.githubusercontent.com")
    try:
        proc = subprocess.Popen([exe, "--background"], cwd=home, env=env)
    except OSError as err:
        if err.errno in (errno.EPERM, errno.EACCES):
            raise LaunchRejected("OS denied execution") from err
        raise
    try:
        end = time.monotonic() + 30
        while not session.exists():
            if proc.poll() == -signal.SIGKILL:
                raise LaunchRejected("process received SIGKILL before startup")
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
        if proc.poll() is None:
            proc.terminate()
            try:
                proc.wait(timeout=15)
            except subprocess.TimeoutExpired:
                proc.kill()
                proc.wait()
                raise
            assert proc.returncode == 0 and not session.exists(), "Shutdown failed"


def wait(call, cmd="", value=""):
    v = call(cmd, value)
    end = time.monotonic() + 150
    while v["Task"] or (not v["Checked"] and not v["Error"]):
        assert time.monotonic() < end, "Updater timeout"
        time.sleep(0.3)
        v = call()
    return v


def check_bundle():
    for path in (staged, apps / bundle, apps / program):
        assert subprocess.check_output(["/usr/bin/xattr", "-p", "com.apple.quarantine", path]).strip()
    with zipfile.ZipFile(new_pkg) as z:
        assert len(z.namelist()) == 4
        for item in z.namelist():
            assert item.startswith("Tezos Baker.app/Contents/") and ".." not in Path(item).parts
            assert (apps / item).read_bytes() == z.read(item)
    backup, = apps.glob(".Tezos-Baker-backup-*")
    for folder, version in ((backup, old), (apps, new)):
        info = plistlib.loads((folder / bundle / "Contents/Info.plist").read_bytes())
        assert info["CFBundleVersion"] == info["CFBundleShortVersionString"] == version
    assert (backup / program).read_bytes() == original
    print("Confirmed apply replaced the app. Quarantine, installed files and 0.3.1 backup verified.", flush=True)


def check_restart(path):
    with controller(path, new) as api:
        v = wait(api)
        if v["Error"] == "network":
            print("Retrying public release lookup after restart", flush=True)
            v = wait(api, "updateCheck")
        assert not v["Error"] and not v["Latest"] and not v["Ready"] and not v["Restart"], (v["Error"], v["Latest"])
    print("0.3.2 retained the profile. Events present. Native alerts off. No update loop.", flush=True)


print("Testing macOS", platform.machine(), flush=True)
old_pkg, new_pkg = package(sys.argv[1], old), package(sys.argv[2], new)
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
    profile = home / "Library/Application Support/TezosBaker"
    profile.mkdir(mode=0o700, parents=True)
    for name, cfg in [("preferences", dict(Network="shadownet", Language="ja")),
                      ("updates", dict(Daily=True, Download=True, Previews=False, Automatic=False))]:
        file = profile / (name + ".json")
        file.write_text(json.dumps(cfg))
        file.chmod(0o600)
    exe = unpack(old_pkg, apps)
    original = exe.read_bytes()
    staged = profile / "updates" / new_pkg.name
    assert not staged.exists()
    check_stable_and_prepare(exe)
    with controller(exe, old) as api:
        # Startup scheduler, with a check-only retry for feed propagation. Never issue updateFetch.
        v = wait(api)
        for delay in (5, 15, 30, 45):
            if v["Error"] != "network" and (v["Error"] or v["Latest"]):
                break
            print("Retrying updateCheck for public feed", v["Error"] or "not visible", flush=True)
            time.sleep(delay)
            v = wait(api, "updateCheck")
        assert not v["Error"] and v["Preview"] and v["Latest"] == new and v["Ready"], (v["Error"], v["Latest"])
        assert staged.stat().st_size == v["Size"] == v["Total"] == v["Done"] > 0 and exe.read_bytes() == original and not v["Restart"]
        assert staged.read_bytes() == new_pkg.read_bytes()
        print("0.3.1 automatically downloaded", staged.name, digest(staged), "and waited for consent", flush=True)
        for delay in (0, 5, 15):
            time.sleep(delay)
            assert not v["Block"] and v["Ready"]
            v = wait(api, "updateApply", v["Nonce"])
            if v["Error"] != "network":
                break
            print("Retrying apply after a transient feed lookup failure", flush=True)
        assert v["Restart"] and not v["Error"], v["Error"]
        check_bundle()
    try:
        check_restart(exe)
        print("Relaunched installed 0.3.2 in background mode", flush=True)
    except LaunchRejected as err:
        # Leave quarantine in place. Run a separate control using the verified new release.
        print("::warning::Installed bundle could not launch (" + str(err) + "). Checking the separate release build.", flush=True)
        check_restart(unpack(new_pkg, home / "control"))
        print("Control build only. Relaunch of the installed bundle remains unverified.", flush=True)
        raise
