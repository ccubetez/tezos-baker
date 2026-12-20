#!/usr/bin/env python3
"""После npm ci и npm run build запустите python3 scripts/package.py."""

import argparse
from concurrent.futures import ThreadPoolExecutor
import gzip
import hashlib
import io
import os
from pathlib import Path
import plistlib
import shutil
import stat
import struct
import subprocess
import tarfile
import tempfile
import zipfile

from release import check_version


ROOT = Path(__file__).resolve().parents[1]
ASSETS = ROOT / "assets"
RELEASE = ROOT / "release"
VERSION = check_version()
ARCHES = ("amd64", "arm64")
APP_NAME = "Tezos Baker"
MAINTAINER = "ccubetez <159927332+ccubetez@users.noreply.github.com>"


def source_epoch():
    # 1980-01-01 UTC соответствует стандартному времени ZipInfo.
    value = os.environ.get("SOURCE_DATE_EPOCH", "315532800")
    if not value.isascii() or not value.isdigit() or len(value) > 10 or int(value) > 0xFFFFFFFF:
        raise SystemExit("SOURCE_DATE_EPOCH должен содержать время Unix от 0 до 4294967295")
    return int(value)


def build(work, target, arch):
    dest = work / f"{target}-{arch}"
    subprocess.run(
        ["go", "build", "-buildvcs=false", "-trimpath", "-ldflags", "-s -w", "-o", dest, "."],
        env=dict(os.environ, GOOS=target, GOARCH=arch, CGO_ENABLED="0"),
        cwd=ROOT, check=True,
    )


def universal(work):
    # Две неизменённые секции Mach-O. Выравнивание на 16 КиБ для Apple Silicon.
    data = bytearray(struct.pack(">II", 0xCAFEBABE, 2) + bytes(40))
    for i, arch in enumerate(ARCHES):
        binary = (work / f"darwin-{arch}").read_bytes()
        magic, cpu, subtype, kind = struct.unpack_from("<4I", binary)
        expected = 0x01000007 if arch == "amd64" else 0x0100000C
        if magic != 0xFEEDFACF or cpu != expected or kind != 2:
            raise ValueError(f"Недопустимый формат Darwin {arch}")
        data.extend(bytes(-len(data) % (1 << 14)))
        struct.pack_into(">5I", data, 8 + 20 * i, cpu, subtype, len(data), len(binary), 14)
        data.extend(binary)
    return data


def macos(work, copyright_text):
    result = work / f"Tezos-Baker-{VERSION}-macOS.zip"
    base = APP_NAME + ".app/Contents/"
    program = base + "MacOS/tezos-baker"
    info = plistlib.dumps({
        "CFBundleDisplayName": APP_NAME,
        "CFBundleName": APP_NAME,
        "CFBundleExecutable": "tezos-baker",
        "CFBundleIconFile": "tezos-baker.icns",
        "CFBundleIdentifier": "org.tezosbaker.desktop",
        "CFBundleInfoDictionaryVersion": "6.0",
        "CFBundlePackageType": "APPL",
        "CFBundleShortVersionString": VERSION,
        "CFBundleVersion": VERSION,
        "CFBundleDevelopmentRegion": "ru",
        "LSMinimumSystemVersion": "14.0",
        "LSApplicationCategoryType": "public.app-category.utilities",
        "LSUIElement": True,
        "NSHighResolutionCapable": True,
    })
    files = {
        program: universal(work),
        base + "Info.plist": info,
        base + "Resources/tezos-baker.icns": (ASSETS / "tezos-baker.icns").read_bytes(),
        base + "Resources/ThirdPartyLicenses.txt": copyright_text.encode(),
    }
    with zipfile.ZipFile(result, "w") as archive:
        for path, data in files.items():
            entry = zipfile.ZipInfo(path)
            entry.create_system = 3
            mode = 0o755 if path == program else 0o644
            entry.external_attr = (stat.S_IFREG | mode) << 16
            archive.writestr(entry, data, compress_type=zipfile.ZIP_DEFLATED)
    with zipfile.ZipFile(result) as archive:
        if archive.testzip() or archive.getinfo(program).external_attr >> 16 != 0o100755:
            raise ValueError("Повреждён ZIP или потеряно право на запуск")
    return result


def macos_tarball(archive):
    # Резервный формат с теми же файлами приложения и правами на запуск.
    result = archive.with_suffix(".tar.gz")
    epoch = source_epoch()
    with zipfile.ZipFile(archive) as source, result.open("wb") as raw, \
            gzip.GzipFile(filename="", mode="wb", fileobj=raw, mtime=epoch) as gz, \
            tarfile.open(fileobj=gz, mode="w", format=tarfile.USTAR_FORMAT) as dest:
        for entry in source.infolist():
            info = tarfile.TarInfo(entry.filename)
            info.mode = (entry.external_attr >> 16) & 0o777
            info.mtime = epoch
            data = source.read(entry)
            info.size = len(data)
            dest.addfile(info, io.BytesIO(data))
    with tarfile.open(result, "r:gz") as tar, zipfile.ZipFile(archive) as source:
        for entry in source.infolist():
            member = tar.getmember(entry.filename)
            if tar.extractfile(member).read() != source.read(entry) or member.mode != (entry.external_attr >> 16) & 0o777:
                raise ValueError("Повреждён резервный архив macOS")
    return result


def debian(work, arch, copyright_text):
    package = work / f"package-{arch}"
    binary = package / "usr/bin/tezos-baker"
    binary.parent.mkdir(parents=True)
    shutil.copyfile(work / f"linux-{arch}", binary)
    with binary.open("rb") as f:
        header = f.read(20)
    machine = 62 if arch == "amd64" else 183
    if header[:6] != b"\x7fELF\x02\x01" or struct.unpack_from("<H", header, 18)[0] != machine:
        raise ValueError(f"Недопустимый формат Linux {arch}")
    share = package / "usr/share"
    for folder, filename in [
        ("applications", "tezos-baker.desktop"),
        ("icons/hicolor/512x512/apps", "tezos-baker.png"),
    ]:
        (share / folder).mkdir(parents=True)
        shutil.copyfile(ASSETS / filename, share / folder / filename)
    doc = share / "doc/tezos-baker"
    doc.mkdir(parents=True)
    (doc / "copyright").write_text(copyright_text, encoding="utf-8")
    (package / "DEBIAN").mkdir()
    (package / "DEBIAN/control").write_text(f"""Package: tezos-baker
Version: {VERSION}
Architecture: {arch}
Section: net
Priority: optional
Maintainer: {MAINTAINER}
Homepage: https://github.com/ccubetez/tezos-baker
Depends: ca-certificates, gpg, python3, python3-gi, gir1.2-gtk-3.0, gir1.2-secret-1, gir1.2-webkit2-4.1, xdg-utils
Recommends: systemd, libnotify-bin, gnome-keyring | org.freedesktop.secrets
Description: Local node and baker for Tezos
 Desktop interface to configure and monitor Octez on Shadownet and Mainnet.
""", encoding="utf-8")
    # dpkg-deb ограничивает время сверху, поэтому явно нормализуем и
    # более ранние метки файлов, а также права независимо от umask.
    epoch = source_epoch()
    for path in (package, *package.rglob("*")):
        path.chmod(0o755 if path.is_dir() or path == binary else 0o644)
        os.utime(path, (epoch, epoch))
    result = work / f"tezos-baker_{VERSION}_{arch}.deb"
    subprocess.run(
        ["dpkg-deb", "--root-owner-group", "-Zxz", "-z5", "--build", package, result],
        env=dict(os.environ, SOURCE_DATE_EPOCH=str(epoch), DPKG_DEB_THREADS_MAX="1", LC_ALL="C"),
        check=True,
    )
    return result


def licenses():
    goroot = Path(subprocess.check_output(["go", "env", "GOROOT"], text=True).strip())
    texts = ["Go\n" + (goroot / "LICENSE").read_text(encoding="utf-8")]
    subprocess.run(["go", "mod", "download"], cwd=ROOT, check=True)
    for module in ("golang.org/x/crypto", "golang.org/x/sys", "github.com/ebitengine/purego"):
        directory = subprocess.check_output(
            ["go", "list", "-m", "-f", "{{.Dir}}", module], cwd=ROOT, text=True
        ).strip()
        texts.append(module + "\n" + (Path(directory) / "LICENSE").read_text(encoding="utf-8"))
    for lib in ("react", "react-dom", "scheduler", "lucide-react"):
        license_path = ROOT / "node_modules" / lib / "LICENSE"
        texts.append(lib + "\n" + license_path.read_text(encoding="utf-8"))
    return "\n\n".join(texts)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--target", choices=("all", "linux", "macos"), default="all")
    target = parser.parse_args().target
    platforms = {"linux": ["linux"], "macos": ["darwin"], "all": ["linux", "darwin"]}[target]
    for name in ("index.html", "main.css", "main.js", "logo.svg", "wallet.html", "wallet.js", "wallet.css"):
        if not (ROOT / "ui/dist" / name).is_file():
            raise SystemExit("Отсутствует собранный интерфейс. Выполните npm ci и npm run build.")
    os.umask(0o022)
    RELEASE.mkdir(exist_ok=True)
    notices = licenses()
    with tempfile.TemporaryDirectory(dir=RELEASE) as tmp:
        work = Path(tmp)
        with ThreadPoolExecutor(max_workers=2) as pool:
            jobs = [pool.submit(build, work, p, a) for p in platforms for a in ARCHES]
            for job in jobs:
                job.result()
        results = []
        if "darwin" in platforms:
            results.append(macos(work, notices))
            results.append(macos_tarball(results[-1]))
        if "linux" in platforms:
            results.extend(debian(work, arch, notices) for arch in ARCHES)
        for path in results:
            print(hashlib.sha256(path.read_bytes()).hexdigest(), path.name)
            path.replace(RELEASE / path.name)


if __name__ == "__main__":
    main()
