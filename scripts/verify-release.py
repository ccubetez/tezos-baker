#!/usr/bin/env python3
"""Проверка содержимого сборок и создание или сверка SHA256SUMS.txt на Linux."""

import argparse
import hashlib
import io
from pathlib import Path
import plistlib
import stat
import struct
import subprocess
import tarfile
import zipfile

from package import MAINTAINER, VERSION


ROOT = Path(__file__).resolve().parents[1]
OUT = ROOT / "release"
DIST = ROOT / "ui/dist"


def require(ok, message):
    if not ok:
        raise SystemExit(message)


def verify_ui(binary, name):
    # Версию, показанную в приложении и переданную в updater, Go берёт
    # из встроенного package.json, независимо от метаданных контейнера.
    require((ROOT / "package.json").read_bytes() in binary, f"{name} не содержит текущий package.json")
    # При повторной проверке на этапе публикации каталог сборки может отсутствовать.
    if DIST.is_dir():
        for path in ("main.js", "main.css", "wallet.js"):
            data = (DIST / path).read_bytes()
            require(data and data in binary, f"{name} не содержит текущий {path}")


def macos(archive, backup):
    base = "Tezos Baker.app/Contents/"
    program = base + "MacOS/tezos-baker"
    plist = base + "Info.plist"
    # Те же ограничения, что в internal/updates/apply_bundle.go.
    expected = {program: 96 << 20, plist: 64 << 10, base + "Resources/tezos-baker.icns": 16 << 20,
                base + "Resources/ThirdPartyLicenses.txt": 2 << 20}
    with zipfile.ZipFile(archive) as z, tarfile.open(backup, "r:gz") as t:
        require(sorted(z.namelist()) == sorted(t.getnames()) == sorted(expected), "Неверный состав архивов macOS")
        for path in expected:
            item = t.getmember(path)
            mode = 0o755 if path == program else 0o644
            entry = z.getinfo(path)
            require(item.type == tarfile.REGTYPE and not item.linkname and not item.pax_headers
                    and item.uid == item.gid == 0 and item.mode == mode
                    and entry.external_attr >> 16 == stat.S_IFREG | mode,
                    f"Неверные права в архиве macOS для {path}")
            require(0 < item.size == entry.file_size <= expected[path]
                    and t.extractfile(item).read() == z.read(path), f"Архивы различаются в {path}")
        info = plistlib.loads(z.read(plist))
        binary = z.read(program)
    require(info["CFBundleExecutable"] == "tezos-baker" and info["CFBundleIdentifier"] == "org.tezosbaker.desktop"
            and info["CFBundlePackageType"] == "APPL"
            and info["CFBundleShortVersionString"] == info["CFBundleVersion"] == VERSION, "Неверный Info.plist")
    require(len(binary) >= 48 and struct.unpack_from(">II", binary) == (0xCAFEBABE, 2),
            "Ожидается универсальный файл macOS")
    end = 48
    for i, cpu in enumerate((0x01000007, 0x0100000C)):
        arch, subtype, offset, size, align = struct.unpack_from(">5I", binary, 8 + 20 * i)
        require(arch == cpu and align == 14 and offset % 16384 == 0 and size >= 32 and end <= offset <= len(binary) - size,
                "Повреждена таблица архитектур macOS")
        end = offset + size
        part = binary[offset:end]
        require(struct.unpack_from("<4I", part) == (0xFEEDFACF, cpu, subtype, 2), "Неверный заголовок Mach-O")
        verify_ui(part, archive.name)
    require(end == len(binary), "Лишние данные в универсальном файле macOS")


def debian(package, arch, machine):
    def dpkg(*args):
        return subprocess.check_output(["dpkg-deb", *args, package])

    fmt = "--showformat=${Package} ${Version} ${Architecture} ${Maintainer}"
    require(dpkg(fmt, "--show").decode() == f"tezos-baker {VERSION} {arch} {MAINTAINER}",
            f"Неверные поля в {package.name}")
    program = "./usr/bin/tezos-baker"
    files = [program, "./usr/share/applications/tezos-baker.desktop", "./usr/share/doc/tezos-baker/copyright",
             "./usr/share/icons/hicolor/512x512/apps/tezos-baker.png"]
    # Читаем архивы в памяти без распаковки на диск и запуска сценариев установки.
    for flag, expected in (("--ctrl-tarfile", ["./control"]), ("--fsys-tarfile", files)):
        with tarfile.open(fileobj=io.BytesIO(dpkg(flag))) as t:
            require(sorted(i.name for i in t if not i.isdir()) == sorted(expected), f"Неверный состав {package.name}")
            seen = set()
            for item in t:
                mode = 0o755 if item.isdir() or item.name == program else 0o644
                if item.isdir():
                    valid = item.size == 0 and any(path.startswith(item.name + "/") for path in expected)
                else:
                    limit = (96 if item.name == program else 8) << 20
                    valid = item.type == tarfile.REGTYPE and 0 < item.size <= limit
                require(valid and item.name not in seen and not item.linkname and not item.pax_headers
                        and item.mode == mode and item.uid == item.gid == 0, f"Неверный файл или права {item.name}")
                seen.add(item.name)
            if program in expected:
                data = t.extractfile(program).read()
                require(len(data) >= 20 and data[:6] == b"\x7fELF\x02\x01" and struct.unpack_from("<H", data, 18)[0] == machine,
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
    require(OUT.is_dir() and not OUT.is_symlink() and
            all(p in [*packages, manifest] and p.is_file() and not p.is_symlink() for p in OUT.iterdir()),
            "В release есть посторонние файлы или ссылки")
    require(all(p.is_file() and 0 < p.stat().st_size <= 128 << 20 for p in packages),
            "Неполный комплект или превышен лимит обновления")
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
