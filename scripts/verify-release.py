#!/usr/bin/env python3
"""Проверка содержимого сборок и создание или сверка SHA256SUMS.txt на Linux."""

import argparse
import hashlib
import io
import json
from pathlib import Path
import plistlib
import stat
import struct
import subprocess
import tarfile
import zipfile


ROOT = Path(__file__).resolve().parents[1]
OUT = ROOT / "release"
VERSION = json.loads((ROOT / "package.json").read_text())["version"]
DIST = ROOT / "ui/dist"


def require(ok, message):
    if not ok:
        raise SystemExit(message)


def verify_ui(binary, name):
    # При повторной проверке на этапе публикации каталог сборки может отсутствовать.
    if DIST.is_dir():
        for path in ("main.js", "main.css", "wallet.js"):
            data = (DIST / path).read_bytes()
            require(data and data in binary, f"{name} не содержит текущий {path}")


def macos(archive, backup):
    base = "Tezos Baker.app/Contents/"
    program = base + "MacOS/tezos-baker"
    plist = base + "Info.plist"
    expected = [program, plist, base + "Resources/tezos-baker.icns", base + "Resources/ThirdPartyLicenses.txt"]
    with zipfile.ZipFile(archive) as z, tarfile.open(backup, "r:gz") as t:
        require(sorted(z.namelist()) == sorted(t.getnames()) == sorted(expected), "Неверный состав архивов macOS")
        for path in expected:
            item = t.getmember(path)
            mode = 0o755 if path == program else 0o644
            require(item.isfile() and item.mode == mode and z.getinfo(path).external_attr >> 16 == stat.S_IFREG | mode,
                    f"Неверные права в архиве macOS для {path}")
            require(item.size and t.extractfile(item).read() == z.read(path), f"Архивы различаются в {path}")
        info = plistlib.loads(z.read(plist))
        binary = z.read(program)
    require(info["CFBundleExecutable"] == "tezos-baker" and info["CFBundleIdentifier"] == "org.tezosbaker.desktop"
            and info["CFBundleShortVersionString"] == info["CFBundleVersion"] == VERSION, "Неверный Info.plist")
    require(struct.unpack_from(">II", binary) == (0xCAFEBABE, 2), "Ожидается универсальный файл macOS")
    end = 48
    for i, cpu in enumerate((0x01000007, 0x0100000C)):
        arch, subtype, offset, size, align = struct.unpack_from(">5I", binary, 8 + 20 * i)
        require(arch == cpu and align == 14 and offset % 16384 == 0 and end <= offset < offset + size <= len(binary),
                "Повреждена таблица архитектур macOS")
        end = offset + size
        part = binary[offset:end]
        require(struct.unpack_from("<4I", part) == (0xFEEDFACF, cpu, subtype, 2), "Неверный заголовок Mach-O")
        verify_ui(part, archive.name)


def debian(package, arch, machine):
    def dpkg(*args):
        return subprocess.check_output(["dpkg-deb", *args, package])

    fmt = "--showformat=${Package} ${Version} ${Architecture}"
    require(dpkg(fmt, "--show").decode() == f"tezos-baker {VERSION} {arch}", f"Неверные поля в {package.name}")
    program = "./usr/bin/tezos-baker"
    files = [program, "./usr/share/applications/tezos-baker.desktop", "./usr/share/doc/tezos-baker/copyright",
             "./usr/share/icons/hicolor/512x512/apps/tezos-baker.png"]
    # Читаем архивы в памяти без распаковки на диск и запуска сценариев установки.
    for flag, expected in (("--ctrl-tarfile", ["./control"]), ("--fsys-tarfile", files)):
        with tarfile.open(fileobj=io.BytesIO(dpkg(flag))) as t:
            require(sorted(i.name for i in t if not i.isdir()) == sorted(expected), f"Неверный состав {package.name}")
            for item in t:
                mode = 0o755 if item.isdir() or item.name == program else 0o644
                valid = any(path.startswith(item.name + "/") for path in expected) if item.isdir() else item.isfile() and item.size
                require(valid and item.mode == mode and item.uid == item.gid == 0, f"Неверный файл или права {item.name}")
            if program in expected:
                data = t.extractfile(program).read()
                require(data[:6] == b"\x7fELF\x02\x01" and struct.unpack_from("<H", data, 18)[0] == machine,
                        f"Неверный ELF в {package.name}")
                verify_ui(data, package.name)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--check", action="store_true", help="Сверить суммы без изменения файла")
    args = parser.parse_args()
    archive = OUT / f"Tezos-Baker-{VERSION}-macOS.zip"
    backup = archive.with_suffix(".tar.gz")
    linux = {arch: OUT / f"tezos-baker_{VERSION}_{arch}.deb" for arch in ("amd64", "arm64")}
    manifest = OUT / "SHA256SUMS.txt"
    packages = [archive, backup, *linux.values()]
    require(all(p in [*packages, manifest] and p.is_file() and not p.is_symlink() for p in OUT.iterdir()),
            "В release есть посторонние файлы или ссылки")
    sums = "".join(f"{hashlib.sha256(p.read_bytes()).hexdigest()}  {p.name}\n" for p in packages)
    if args.check:
        require(manifest.read_bytes() == sums.encode(), "Контрольные суммы не совпадают")
    macos(archive, backup)
    debian(linux["amd64"], "amd64", 62)
    debian(linux["arm64"], "arm64", 183)
    if not args.check:
        manifest.write_text(sums)
    print(sums, end="")


if __name__ == "__main__":
    main()
