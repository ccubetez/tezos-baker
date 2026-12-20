"""Upgrade an installed macOS app and test that exact bundle, preserving quarantine."""
import plistlib
import subprocess
import sys
import tempfile
import zipfile
from pathlib import Path

from upgrade_100 import digest, new, old, package, restart, update

assert sys.platform == "darwin"
bundle = Path("Tezos Baker.app")
program = bundle / "Contents/MacOS/tezos-baker"
previous, reference = package(old), package(new)

with tempfile.TemporaryDirectory() as tmp:
    home = Path(tmp).resolve()
    apps = home / "Applications"
    profile = home / "Library/Application Support/TezosBaker"
    apps.mkdir()
    subprocess.run(["/usr/bin/ditto", "-x", "-k", previous, apps], check=True)
    exe = apps / program
    original = exe.read_bytes()
    with zipfile.ZipFile(previous) as archive:
        assert original == archive.read(str(program))
    if old == "0.3.2":
        assert digest(exe) == "e457831c55d857fc8f7ec67e7691d0a62dec88aefa820723773ef97a84d1a1b4"
    staged, replaced = update(exe, home, profile, reference)
    assert replaced and exe.read_bytes() != original
    for target in (staged, apps / bundle, exe):
        assert subprocess.check_output(["/usr/bin/xattr", "-p", "com.apple.quarantine", target]).strip()
    backup, = apps.glob(".Tezos-Baker-backup-*")
    for folder, version, package_file in ((backup, old, previous), (apps, new, reference)):
        info = plistlib.loads((folder / bundle / "Contents/Info.plist").read_bytes())
        assert info["CFBundleVersion"] == info["CFBundleShortVersionString"] == version
        with zipfile.ZipFile(package_file) as archive:
            assert len(archive.namelist()) == 4
            for item in archive.namelist():
                assert item.startswith("Tezos Baker.app/Contents/") and ".." not in Path(item).parts
                assert (folder / item).read_bytes() == archive.read(item)
    print("Both installed and backup bundles matched their archives. Quarantine was retained.")
    # Do not bypass Gatekeeper or substitute a fresh extraction if startup fails.
    restart(exe, home, profile, "In-app replacement, backup and quarantine checked")
