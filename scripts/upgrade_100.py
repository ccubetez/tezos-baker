"""Shared live updater checks on disposable GitHub runners. No signer, node or real wallet."""
import hashlib
import json
import os
import platform
import subprocess
import sys
import time
from contextlib import contextmanager
from http.client import HTTPConnection
from pathlib import Path

if not __debug__ or os.getenv("RUNNER_ENVIRONMENT") != "github-hosted" or os.geteuid() == 0:
    raise SystemExit("A disposable GitHub-hosted runner and enabled assertions are required")
if os.getenv("GITHUB_REPOSITORY") != "ccubetez/tezos-baker" or os.getenv("GITHUB_REF") != "refs/heads/release/verify-1.0.0":
    raise SystemExit("Unexpected repository or branch")
old, new = os.environ["OLD"], "1.0.0"
assert old in ("0.3.2", "0.3.3") and sys.platform in ("darwin", "linux")
arch = {"arm64": "arm64", "aarch64": "arm64", "x86_64": "amd64"}[platform.machine()]
address = "tz1bqaaHdXY8sx6SLQUsQMuheL1SiGGvhwmF"  # Public test address only.
history = Path("published-main/docs/SHA256SUMS.txt")


def digest(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()


def name(version):
    if sys.platform == "darwin":
        return f"Tezos-Baker-{version}-macOS.zip"
    return f"tezos-baker_{version}_{arch}.deb"


def fetch(root, version, asset):
    url = f"https://github.com/ccubetez/tezos-baker/releases/download/v{version}/{asset}"
    subprocess.run(["curl", "--fail", "--silent", "--show-error", "--location", "--proto", "=https",
                    "--proto-redir", "=https", "--max-redirs", "2", "--retry", "3", "--max-time", "75",
                    "--max-filesize", str(128 << 20), "--output", root / asset, url], check=True)


def package(version, download=False):
    root = Path("old" if version == old else "new").resolve()
    names = [f"Tezos-Baker-{version}-macOS.zip", f"Tezos-Baker-{version}-macOS.tar.gz",
             f"tezos-baker_{version}_amd64.deb", f"tezos-baker_{version}_arm64.deb"]
    if version != "0.3.3" and download:
        root.mkdir()
        for asset in ("SHA256SUMS.txt", name(version)):
            fetch(root, version, asset)
    lines = (root / "SHA256SUMS.txt").read_text().splitlines()
    assert len(lines) == len(names)
    assert sorted(line[66:] for line in lines) == sorted(names)
    if version != "0.3.3":
        published = [line for line in history.read_text().splitlines() if line[66:] in names]
        assert sorted(lines) == sorted(published), f"Public checksum manifest differs from main for {version}"
    else:
        for asset in names:
            assert digest(root / asset) + "  " + asset in lines, f"Source artifact mismatch for {asset}"
    pkg = root / name(version)
    assert pkg.is_file() and not pkg.is_symlink() and 0 < pkg.stat().st_size <= 128 << 20
    checksum = digest(pkg)
    assert checksum + "  " + pkg.name in lines
    print("Verified", pkg.name, checksum)
    return pkg


@contextmanager
def controller(exe, home, profile, version, prepare=False):
    session = profile / "session.json"
    assert not session.exists()
    env = dict(PATH=os.defpath, HOME=str(home), TMPDIR=str(home), XDG_CONFIG_HOME=str(home),
               HTTP_PROXY="http://127.0.0.1:1", HTTPS_PROXY="http://127.0.0.1:1",
               NO_PROXY="api.github.com,github.com,release-assets.githubusercontent.com,objects.githubusercontent.com")
    proc = subprocess.Popen([exe, "--background"], cwd=home, env=env)
    try:
        deadline = time.monotonic() + 30
        while not session.exists():
            assert proc.poll() is None and time.monotonic() < deadline, ("Startup failed", version, proc.returncode)
            time.sleep(0.1)
        auth = json.loads(session.read_text())

        def api(cmd="", value="", reject=False):
            conn = HTTPConnection("127.0.0.1", auth["Port"], timeout=10)
            try:
                body = json.dumps(dict(Cmd=cmd, Value=value)) if cmd else None
                conn.request("POST" if cmd else "GET", "/api/action" if cmd else "/api/state", body,
                             {"Authorization": "Bearer " + auth["Token"], "Content-Type": "application/json"})
                r = conn.getresponse()
                if reject:
                    assert r.status == 409, (cmd, r.status)
                    return
                assert r.status == 200, (cmd, r.status)
                s = json.load(r)
            finally:
                conn.close()
            assert s["Phase"] == "idle" and s["Baker"] == s["DAL"] == s["ManagedSigner"] == "off"
            assert s["Language"] == "ja" and s["Config"]["Network"] == "shadownet"
            assert not s["Watchdog"]["Armed"] and not s["Wallet"]["Busy"] and not s["Wallet"]["Connected"]
            v = s["Updates"]
            assert v["Current"] == version and not v["Previews"] and not v["Automatic"]
            if not prepare:
                assert v["Daily"] and v["Download"]
                cfg = s["Config"]
                assert cfg["Theme"] == "light" and cfg["Address"] == address and cfg["PayoutFee"] == "5.25"
                assert cfg["Wizard"] == "dashboard" and s["Watchdog"]["Enabled"]
                assert s["Center"]["Scope"] and not s["Center"]["Native"]
                if version != "0.3.2":
                    assert not s["Ledger"]["Selected"] and not s["Ledger"]["Busy"]
            return v

        api()
        yield api
    finally:
        if proc.poll() is None:
            proc.terminate()
            try:
                proc.wait(timeout=15)
            except subprocess.TimeoutExpired:
                proc.kill()
                proc.wait()
                raise
        assert proc.returncode == 0 and not session.exists(), ("Shutdown failed", version, proc.returncode)


def wait(api, cmd="", value=""):
    v = api(cmd, value)
    deadline = time.monotonic() + 180
    while v["Task"] or (not v["Checked"] and not v["Error"]):
        assert time.monotonic() < deadline, "Updater timeout"
        time.sleep(0.3)
        v = api()
    return v


def history_fixture(profile):
    # Disposable high-water mark and matching journal. No signing key is present.
    signer = profile / "shadownet-signer"
    marker = signer / "blocks_high_watermark"
    checkpoint = profile / "guards" / ("signer-" + address + ".json")
    data = b"[17]"
    buf = f'"{marker.name}" {len(data)}\n'.encode() + data
    journal = dict(Directory=str(signer), Network="NetXsqzbfFenSTS", Running=False,
                   Digest=hashlib.sha256(buf).hexdigest())
    return {marker: data, checkpoint: json.dumps(journal).encode()}


def prepare_profile(exe, home, profile):
    profile.mkdir(mode=0o700, parents=True)
    prefs = profile / "preferences.json"
    prefs.write_text(json.dumps(dict(Network="shadownet", Language="ja")))
    prefs.chmod(0o600)
    with controller(exe, home, profile, old, prepare=True) as api:
        assert not api()["Daily"]
        api("theme", "light")
        api("wizard", "dashboard")
        api("watchdog", "shadownet:on")
        api("address", address)
        api("payoutFee", "shadownet:" + address + ":5.25")
    settings = profile / "updates.json"
    settings.write_text(json.dumps(dict(Daily=True, Download=True, Previews=False, Automatic=False)))
    settings.chmod(0o600)
    for path, data in history_fixture(profile).items():
        path.parent.mkdir(mode=0o700, exist_ok=True)
        with path.open("xb") as f:
            f.write(data)
        path.chmod(0o600)
    assert not (profile / "updates" / name(new)).exists()
    print("Cold profile prepared for", old, "with daily checks, app downloads and stable releases only")


def update(exe, home, profile, reference):
    prepare_profile(exe, home, profile)
    before = digest(exe)
    staged = profile / "updates" / reference.name
    with controller(exe, home, profile, old) as api:
        # The unmodified app schedules the initial check. No explicit fetch request.
        v = wait(api)
        for delay in (5, 15, 30, 45):
            if v["Error"] != "network" and (v["Error"] or v["Latest"]):
                break
            print("Retrying public release lookup", v["Error"] or "not visible")
            time.sleep(delay)
            v = wait(api, "updateCheck")
        assert v["Checked"] and not v["Error"] and not v["Preview"] and v["Latest"] == new and v["Ready"], (v["Error"], v["Latest"])
        assert staged.stat().st_size == v["Size"] == v["Done"] == v["Total"] > 0
        assert staged.read_bytes() == reference.read_bytes() and digest(exe) == before and not v["Restart"]
        assert not list(profile.rglob(".download-*"))
        print(old, "automatically downloaded", staged.name, digest(staged), "and waited for consent")
        api("updateApply", "invalid", reject=True)
        v = api()
        assert v["Ready"] and not v["Restart"] and digest(exe) == before
        for delay in (0, 5, 15):
            time.sleep(delay)
            assert not v["Block"] and v["Ready"] and v["Nonce"]
            v = wait(api, "updateApply", v["Nonce"])
            if v["Error"] != "network":
                break
        if v["Restart"]:
            assert not v["Error"] and not v["Manual"]
        else:
            assert sys.platform == "linux" and v["Error"] == "manual" and v["Manual"], v["Error"]
            assert digest(exe) == before and staged.read_bytes() == reference.read_bytes()
    return staged, v["Restart"]


def restart(exe, home, profile, method):
    with controller(exe, home, profile, new) as api:
        v = wait(api)
        if v["Error"] == "network":
            v = wait(api, "updateCheck")
        assert v["Checked"] and not v["Error"] and not v["Latest"] and not v["Ready"] and not v["Restart"], (v["Error"], v["Latest"])
    for path, data in history_fixture(profile).items():
        assert not path.is_symlink() and path.read_bytes() == data and (path.stat().st_mode & 0o777) == 0o600
    result = f"PASS {old} → {new}, {sys.platform} {arch}. {method}. Installed executable restarted, profile and signing history fixture retained, no signing or update loop."
    print(result)
    with open(os.environ["GITHUB_STEP_SUMMARY"], "a") as summary:
        print(result, file=summary)


if __name__ == "__main__":
    for version in (old, new):
        package(version, download=True)
