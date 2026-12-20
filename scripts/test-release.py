"""Offline release checks. No GitHub calls, tag creation or writes to project files."""
import hashlib
import json
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch

import release


class ReleaseTests(unittest.TestCase):
    def test_tag_matches_manifest_and_lock(self):
        version = release.check_version()
        self.assertEqual(release.check_version("v" + version), version)
        for tag in [version, "v" + version + "-rc1", "v" + version + ".0", "v1; echo bad"]:
            with self.assertRaises(SystemExit):
                release.check_version(tag)

    def test_links_follow_packages(self):
        next_version = f"{int(release.check_version().split('.')[0]) + 1}.0.0"
        changes = release.updates(next_version)
        self.assertNotIn(release.ROOT / "docs/TESTS.md", changes)
        self.assertNotIn(release.ROOT / "docs/SHA256SUMS.txt", changes)
        for lang in release.LANGUAGES:
            path = release.ROOT / f"docs/README.{lang}.md"
            for name in release.packages(next_version):
                self.assertIn(f"/download/v{next_version}/{name}", changes[path])
        self.assertEqual(changes[release.ROOT / "README.md"].count(f"/download/v{next_version}/"), 4)
        with self.assertRaises(SystemExit):
            release.updates("0.0.0")

    def test_feature_versions_survive_two_releases(self):
        # После публикации прежний номер должен сохраниться в описании функции.
        major = int(release.check_version().split(".")[0]) + 1
        previous, current = f"{major}.0.0", f"{major}.0.1"
        feature = f"**From {previous}**, open **Earnings**."
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            for path, data in release.updates(previous).items():
                target = root / path.relative_to(release.ROOT)
                target.parent.mkdir(parents=True, exist_ok=True)
                target.write_text(data + "\n" + feature + "\n" if path.suffix == ".md" else data)
            with patch.object(release, "ROOT", root):
                updates = release.updates(current)
                for path in [root / "README.md", root / "docs/GUIDE.ru.md",
                             *(root / f"docs/README.{lang}.md" for lang in release.LANGUAGES)]:
                    self.assertIn(feature, updates[path])
                    self.assertEqual(updates[path].count(previous), 1)
                    self.assertIn(f"/releases/tag/v{current})", updates[path])

    def test_release_highlights_and_readme(self):
        for version, title in [("0.2.8", "Earnings and reward history"),
                               ("0.3.0", "Delegators and stakers"),
                               ("0.3.1", "Protocol governance"),
                               ("0.3.2", "Events and notifications"),
                               ("0.3.3", "Ledger hardware signing")]:
            notes = release.notes(version)
            self.assertIn(title, notes)
            for name in release.packages(version):
                self.assertIn(name, notes)
        readme = release.ROOT / "README.md"
        changes = release.updates(release.check_version())
        preview = changes.get(readme, readme.read_text())
        self.assertIn("**From 0.2.8**, open [Earnings]", preview)
        self.assertIn("**From 0.3.0**, open [Delegators]", preview)
        self.assertIn("**From 0.3.1**, open [Governance]", preview)
        self.assertIn("**From 0.3.2**, open [Events](docs/README.en.md#events-and-notifications)", preview)
        self.assertIn("**From 0.3.3**, [use a Ledger](docs/README.en.md#ledger-hardware-signer)", preview)
        guide = release.ROOT / "docs/README.en.md"
        self.assertIn("## Ledger hardware signer", changes.get(guide, guide.read_text()).splitlines())
        self.assertIn("## Events and notifications", changes.get(guide, guide.read_text()).splitlines())

    def test_only_tag_push_can_publish(self):
        with patch.dict("os.environ", {"GITHUB_EVENT_NAME": "workflow_dispatch"}), \
                patch.object(release, "command") as command, self.assertRaises(SystemExit):
            release.publish("1.2.3", {})
        command.assert_not_called()

    def test_release_sequence(self):
        # Имитируем отдельный репозиторий с будущей версией и ответами GitHub.
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            out = root / "release"
            out.mkdir()
            (root / "docs").mkdir()
            (root / "docs/SHA256SUMS.txt").write_text("previous\n")
            tag, sha = "v1.2.3", "a" * 40
            data = []
            for name in release.packages(tag[1:]):
                file = out / name
                file.write_bytes(name.encode())
                data.append(dict(name=name, state="uploaded", digest="sha256:" + hashlib.sha256(file.read_bytes()).hexdigest(),
                                 browser_download_url=f"{release.BASE}/releases/download/{tag}/{name}"))
            draft = dict(id=1, tag_name=tag, prerelease=True, draft=True, assets=data)
            public = dict(draft, draft=False, html_url=release.BASE + "/releases/tag/" + tag)
            env = dict(GITHUB_REPOSITORY=release.REPO, GITHUB_EVENT_NAME="push",
                       GITHUB_REF="refs/tags/" + tag, GITHUB_SHA=sha)
            api = "https://api.github.com/repos/example/releases/1"

            def reply(*args):
                if args[:2] == ("git", "rev-parse"):
                    return sha
                if args[:2] == ("git", "ls-remote"):
                    return f"{sha} refs/heads/main\n{sha} refs/tags/{tag}"
                if args[:3] == ("gh", "release", "view"):
                    return api
                if args[:3] == ("gh", "api", api):
                    return json.dumps(draft)
                if "/releases/tags/" in str(args[-1]):
                    return json.dumps(public)
                return ""

            with patch.dict("os.environ", env), patch.object(release, "ROOT", root), \
                    patch.object(release, "OUT", out), patch("subprocess.run"), patch("builtins.print"), \
                    patch.object(release, "command", side_effect=reply) as command:
                release.publish("1.2.3", {root / "README.md": "ready"})
                self.assertEqual(command.call_args.args, ("git", "push", "origin", "HEAD:refs/heads/main"))
                self.assertTrue((root / "docs/SHA256SUMS.txt").read_text().startswith("previous\n"))
                command.reset_mock()
                data[0]["digest"] = "sha256:incorrect"
                with self.assertRaisesRegex(SystemExit, "do not match"):
                    release.publish("1.2.3", {root / "README.md": "ready"})
                self.assertFalse(any("PATCH" in call.args or "push" in call.args for call in command.call_args_list))


if __name__ == "__main__":
    unittest.main()
