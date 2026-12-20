"""Validate release metadata locally. Only a new version tag in Actions may publish."""
import argparse
import hashlib
import json
import os
from pathlib import Path
import re
import subprocess

ROOT = Path(__file__).resolve().parents[1]
OUT = ROOT / "release"
REPO = "ccubetez/tezos-baker"
BASE = f"https://github.com/{REPO}"
LANGUAGES = {"en": "English", "es": "Español", "fr": "Français", "ja": "日本語", "ru": "Русский"}
NUMBER = r"(?:0|[1-9][0-9]*)"
VERSION = rf"{NUMBER}\.{NUMBER}\.{NUMBER}"


def require(condition, message):
    if not condition:
        raise SystemExit(message)


def command(*args):
    return subprocess.check_output(args, cwd=ROOT, text=True).strip()


def check_version(tag=None):
    version = json.loads((ROOT / "package.json").read_text())["version"]
    lock = json.loads((ROOT / "package-lock.json").read_text())
    require(re.fullmatch(VERSION, version), "Expected version X.Y.Z")
    require(version == lock["version"] == lock["packages"][""]["version"], "Lockfile version mismatch")
    if tag is not None:
        require(tag == f"v{version}", f"Tag must match package.json (v{version})")
    return version


def packages(version):
    return [f"Tezos-Baker-{version}-macOS.zip", f"Tezos-Baker-{version}-macOS.tar.gz",
            f"tezos-baker_{version}_amd64.deb", f"tezos-baker_{version}_arm64.deb", "SHA256SUMS.txt"]


def updates(version):
    # Обновляем только документацию для текущего выпуска. Историю тестов сохраняем.
    index = ROOT / "README.md"
    match = re.search(rf"/releases/tag/v({VERSION})\)", index.read_text())
    require(match, "Missing release link in README.md")
    previous = match[1]
    require(tuple(map(int, previous.split("."))) <= tuple(map(int, version.split("."))),
            "Refusing to downgrade the download links")
    docs = ROOT / "docs"
    guides = [docs / f"README.{lang}.md" for lang in LANGUAGES] + [docs / "GUIDE.ru.md"]
    buttons = [docs / "buttons" / f"{name}.svg" for name in ("macos", "linux-amd64", "linux-arm64")]
    paths = [index, *guides, docs / "PLATFORMS.md", docs / "SIGNER.md", *buttons]
    output = {}
    marker = re.compile(rf"(?<![0-9.]){re.escape(previous)}(?![0-9]|\.[0-9])")
    for path in paths:
        require(path.is_file() and not path.is_symlink(), f"Missing regular file {path}")
        content = path.read_text()
        # Меняем подписи и ссылки на загрузки, но сохраняем версии появления функций.
        updated = "".join(
            marker.sub(version, line) if (
                path in buttons or line.startswith("# ") or f"{BASE}/releases/" in line
                or "tezos-baker_" in line or "Tezos-Baker-" in line
            ) else line
            for line in content.splitlines(keepends=True)
        )
        if path == index or path in guides:
            links = re.findall(r"https://[^)\s]+/releases/download/[^)\s]+", updated)
            expected = [f"{BASE}/releases/download/v{version}/{name}" for name in packages(version)]
            require(f"{BASE}/releases/tag/v{version})" in updated, f"Wrong release page in {path}")
            if path == index:
                expected.pop(1)  # Резервный tar.gz доступен в инструкциях.
                for button, link in zip(buttons, expected):
                    require(f"]({button.relative_to(ROOT)})]({link})" in updated, f"Wrong button {button}")
            require(sorted(links) == sorted(expected), f"Invalid download links in {path}")
        if updated != content:
            output[path] = updated
    return output


def notes(version):
    guides = " · ".join(f"[{label}]({BASE}/blob/main/docs/README.{lang}.md)"
                        for lang, label in LANGUAGES.items())
    mac, alt, x86, arm, sums = packages(version)
    highlights = ""
    if version == "0.3.3":
        highlights = """
### Ledger hardware signing

- Experimental USB support for a separate Ed25519 consensus key. Connect a single compatible Ledger, unlock it on the device and open **Tezos Baking**.
- Review the public address in the setup guide or Baker panel. The app keeps the existing software profile separate. Pairing never changes your on-chain consensus key by itself.
- Confirm any required key change separately in your wallet. Start only after activation, with any other baker for this delegate stopped.
- Each manual launch checks the authorized device and network. Losing the USB connection stops signing. Reconnect and launch manually.
- Test on Shadownet first. Hardware was simulated during development. Physical-device validation is still required.
"""
    elif version == "0.3.2":
        highlights = """
### Events and notifications

- Open **Events** to see upcoming duties in the next 16 blocks, cycle boundaries and voting deadlines. Your local node supplies the estimates.
- When a protocol activation is scheduled, check whether your installed Octez version supports it. If support is unconfirmed, review the available versions in **Updates**.
- Select the bell to read notifications on this computer. Choose which ones also appear on your desktop while the app is running.
- Review today’s or yesterday’s **Daily report**. Uptime covers the time the app observed your baker. Rewards and delegator data use their existing TzKT permissions.
- Set a one-time or recurring reminder to review payouts. Reminders never send funds.
"""
    elif version == "0.3.1":
        highlights = """
### Protocol governance

- Open **Governance** to view the current period, proposals, voting power and results on the selected network. The desktop app reads these from your local node.
- Eligible `tz1` delegates on protocol 026 can support a listed proposal or vote in exploration and promotion. You choose the response and confirm it separately in Temple. Mainnet requires an additional confirmation.
- Try Shadownet first. Cancel if the wallet cannot display the operation details. The app records pending votes locally and never retries a submission automatically.
- Protocol governance is independent of the baker's Liquidity Baking setting.
"""
    elif version == "0.3.0":
        highlights = """
### Delegators and stakers

- Open **Delegators** and allow TzKT to receive your baker’s public address for the selected network. This permission is optional and separate from reward history and payouts.
- Search for an address, compare delegation and stake, and check available staking capacity. Balance history builds from local snapshots over up to 60 days.
- Select a participant to review the payments recorded on this computer. CSV includes current and former participants, even when a filter is active.
- Viewing the list requires no signing. Review and approve transfers separately in **Payouts** and Temple.
"""
    elif version == "0.2.8":
        highlights = """
### Earnings and reward history

- Open **Earnings** to review cycles that ended in the last 7, 30 or 60 days.
- Select a cycle to see reward sources, your own stake return and attestation rate. Export the period as CSV.
- Gross rewards are shown before delegator payouts. Missed rewards include external stakers’ shares and appear separately.
- Reward history uses the existing TzKT permission for this address and network. No wallet signature is required.
"""
    elif version == "0.2.7":
        highlights = """
### Diagnostics and recovery

- Open **Diagnostics** for 14 local checks at startup, after an Octez update and during use.
- Review likely incidents around new missed attestations. Save a local JSON report without logs, addresses or keys.
- After confirmation, retry a failed node, DAL service or sleep inhibitor. These actions do not start signing.
- From 0.2.6, enable pre-releases in **Updates** and check for updates. Stop services before installing.
"""
    return f"""{guides}
{highlights}

Run a Tezos validator on your computer. Choose your language on first launch and start on **Shadownet**.

| Computer | Download under Assets |
| --- | --- |
| macOS 14+, Apple Silicon and Intel | `{mac}` or `{alt}` |
| Debian or Ubuntu, x86-64 | `{x86}` |
| Debian or Ubuntu, ARM64 | `{arm}` |

Check your file against `{sums}`. The macOS app has no Developer ID signature or notarization.
To upgrade, stop and quit the previous version and keep your data folder.

> Mainnet is experimental. Keep your wallet recovery phrase and private key out of the app.
> Only one baker should be able to sign for a given delegate.
"""


def verify_upload(release, tag):
    require(release["tag_name"] == tag and release["prerelease"], "Unexpected release or label")
    assets = release["assets"]
    expected = {p.name: "sha256:" + hashlib.sha256(p.read_bytes()).hexdigest() for p in OUT.iterdir()}
    require(len(assets) == len(expected) and {a["name"] for a in assets} == expected.keys() and all(
        a["state"] == "uploaded" and a["name"] in expected and a.get("digest") == expected[a["name"]]
        and (release["draft"] or a["browser_download_url"] == f"{BASE}/releases/download/{tag}/{a['name']}")
        for a in assets), "Published files do not match the tested packages")


def publish(version, changes):
    tag = f"v{version}"
    require(os.getenv("GITHUB_REPOSITORY") == REPO and os.getenv("GITHUB_EVENT_NAME") == "push"
            and os.getenv("GITHUB_REF") == f"refs/tags/{tag}", "Publication requires a version tag push")
    sha = os.environ["GITHUB_SHA"]
    require(command("git", "rev-parse", "HEAD") == sha and not command("git", "status", "--porcelain"),
            "Expected a clean checkout of the tagged commit")
    require(changes, "This version already has download links")
    subprocess.run(["python3", "scripts/verify-release.py", "--check"], cwd=ROOT, check=True)
    history = ROOT / "docs/SHA256SUMS.txt"
    require(not any(name in history.read_text() for name in packages(version)[:-1]), "Version already released")
    changes[history] = history.read_text().rstrip() + "\n" + (OUT / "SHA256SUMS.txt").read_text()
    # Проверяем изменения локально, в main они попадут только после публикации.
    for path, data in changes.items():
        path.write_text(data)
    command("git", "add", "--", *changes)
    command("git", "diff", "--cached", "--check")
    command("git", "-c", "user.name=github-actions[bot]", "-c",
            "user.email=41898282+github-actions[bot]@users.noreply.github.com",
            "commit", "-m", f"Link verified desktop downloads for {tag}")

    def check_refs():
        ref = f"refs/tags/{tag}"
        refs = command("git", "ls-remote", "origin", "refs/heads/main", ref, ref + "^{}")
        remote = dict(line.split()[::-1] for line in refs.splitlines())
        require(remote.get("refs/heads/main") == remote.get(ref + "^{}", remote.get(ref)) == sha,
                "The version tag must still point at the tip of main")

    check_refs()
    # Не перезаписываем опубликованные пакеты или существующие черновики.
    tags = command("gh", "api", f"repos/{REPO}/releases", "--paginate", "--jq", ".[].tag_name")
    require(tag not in tags.splitlines(), "A draft or published release already uses this tag")
    command("gh", "release", "create", tag, "--verify-tag", "--draft", "--prerelease",
            "--title", f"Tezos Baker {version} · macOS and Linux", "--generate-notes",
            "--notes", notes(version), *(OUT / name for name in packages(version)))
    api = command("gh", "release", "view", tag, "--json", "apiUrl", "--jq", ".apiUrl")
    draft = json.loads(command("gh", "api", api))
    require(draft["draft"], "Expected an unpublished draft")
    verify_upload(draft, tag)
    check_refs()
    command("gh", "api", "--method", "PATCH", api, "-F", "draft=false", "-F", "prerelease=true")
    public = json.loads(command("gh", "api", f"repos/{REPO}/releases/tags/{tag}"))
    require(not public["draft"] and public["id"] == draft["id"], "Release is not public")
    verify_upload(public, tag)
    command("git", "push", "origin", "HEAD:refs/heads/main")
    print(public["html_url"])


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--tag", help="Check the pushed tag against both package manifests")
    parser.add_argument("--publish", action="store_true", help="Only for the release job")
    args = parser.parse_args()
    version = check_version(args.tag)
    changes = updates(version)
    if args.publish:
        publish(version, changes)
    else:
        print(notes(version))
