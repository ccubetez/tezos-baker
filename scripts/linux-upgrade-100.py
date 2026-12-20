"""Upgrade a real Debian package on a disposable GitHub runner and restart the installed file."""
import subprocess
import sys
import tempfile
from pathlib import Path

from upgrade_100 import arch, digest, new, old, package, restart, update

assert sys.platform == "linux"
exe = Path("/usr/bin/tezos-baker")
previous, reference = package(old), package(new)


def check_install(deb, version, scratch):
    expected = f"install ok installed {version} {arch}"
    status = subprocess.check_output(["dpkg-query", "-W", "-f=${Status} ${Version} ${Architecture}", "tezos-baker"], text=True)
    assert status == expected, status
    root = scratch / version
    subprocess.run(["dpkg-deb", "-x", deb, root], check=True)
    for path in root.rglob("*"):
        if path.is_file():
            actual = Path("/") / path.relative_to(root)
            assert not actual.is_symlink() and path.read_bytes() == actual.read_bytes(), str(actual)
    assert exe.read_bytes() == (root / "usr/bin/tezos-baker").read_bytes()
    if version == "0.3.2":
        assert digest(exe) == {"amd64": "d60ed33250baa235892fad68611e4a1a2f019266bbff7b1fefd2a2533a50adb4",
                               "arm64": "a4a70cd929d1db6923973d8735fb76f20bd16731c26cc2fb3d6523356e701c3b"}[arch]
    print("Installed Debian files match", deb.name)


with tempfile.TemporaryDirectory() as tmp:
    home = Path(tmp).resolve()
    profile = home / "TezosBaker"
    check_install(previous, old, home)
    staged, replaced = update(exe, home, profile, reference)
    if replaced:
        method = "In-app system installer"
    else:
        # A headless runner may lack a polkit agent. Only the explicit manual
        # state permits the fallback. Cancellation and every other error fail.
        print("::notice::In-app installation unavailable. Testing the documented manual dpkg path.")
        assert staged.read_bytes() == reference.read_bytes() and not staged.is_symlink()
        subprocess.run(["sudo", "-n", "/usr/bin/dpkg", "--refuse-downgrade", "--install", staged], check=True)
        method = "Automatic download, manual dpkg fallback on a headless runner"
    check_install(reference, new, home)
    restart(exe, home, profile, method)
