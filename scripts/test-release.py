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
                               ("0.3.3", "Ledger hardware signing"),
                               ("1.0.0", "first stable desktop release")]:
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

    def test_stable_release_scope(self):
        body = release.notes("1.0.0")
        for text in ("Shadownet", "Mainnet", "Experimental features", "Ledger", "physical hardware",
                     "no Apple Developer ID", "0.3.2", "0.3.3", "turned off"):
            self.assertIn(text, body)
        self.assertNotIn("enable pre-releases", body)
        for lang in release.LANGUAGES:
            self.assertIn(f"/docs/README.{lang}.md", body)

    def test_only_tag_push_can_publish(self):
        with patch.dict("os.environ", {"GITHUB_EVENT_NAME": "workflow_dispatch"}), \
                patch.object(release, "command") as command, self.assertRaises(SystemExit):
            release.publish("1.2.3", {})
        command.assert_not_called()

    def test_preview_release_sequence(self):
        self.exercise_release("1.2.3", preview=True)

    def test_first_stable_release(self):
        self.exercise_release("1.0.0", preview=False)

    def test_wrong_channel_blocks_publication(self):
        self.exercise_release("1.0.0", preview=False, failure="label")

    def test_wrong_latest_blocks_link_update(self):
        with patch("time.sleep"):
            self.exercise_release("1.0.0", preview=False, failure="latest")

    def test_latest_can_be_delayed(self):
        public = dict(id=100, tag_name="v1.0.0")
        with patch.object(release, "command", side_effect=["{}", json.dumps(public)]) as fetch, patch("time.sleep"):
            release.confirm_latest(public)
        self.assertEqual(fetch.call_count, 2)
        for read in fetch.call_args_list:
            self.assertEqual(read.args, ("gh", "api", f"repos/{release.REPO}/releases/latest"))

    def test_digest_mismatch_blocks_publication(self):
        self.exercise_release("1.0.0", preview=False, failure="digest")

    def exercise_release(self, version, preview, failure=None):
        # Имитируем отдельный репозиторий с будущей версией и ответами GitHub.
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            out = root / "release"
            out.mkdir()
            (root / "docs").mkdir()
            (root / "docs/SHA256SUMS.txt").write_text("previous\n")
            tag, sha = f"v{version}", "a" * 40
            data = []
            for name in release.packages(tag[1:]):
                file = out / name
                file.write_bytes(name.encode())
                data.append(dict(name=name, state="uploaded", digest="sha256:" + hashlib.sha256(file.read_bytes()).hexdigest(),
                                 browser_download_url=f"{release.BASE}/releases/download/{tag}/{name}"))
            if failure == "digest":
                data[0]["digest"] = "sha256:incorrect"
            draft = dict(id=1, tag_name=tag, prerelease=not preview if failure == "label" else preview,
                         draft=True, assets=data)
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
                if str(args[-1]).endswith("/releases/latest"):
                    return json.dumps(dict(public, id=2) if failure == "latest" else public)
                return ""

            with patch.dict("os.environ", env), patch.object(release, "ROOT", root), \
                    patch.object(release, "OUT", out), patch("subprocess.run"), patch("builtins.print"), \
                    patch.object(release, "command", side_effect=reply) as command:
                if failure:
                    error = {"latest": "Latest", "label": "label", "digest": "do not match"}[failure]
                    with self.assertRaisesRegex(SystemExit, error):
                        release.publish(version, {root / "README.md": "ready"})
                    self.assertFalse(any("push" in call.args for call in command.call_args_list))
                    self.assertEqual(any("PATCH" in call.args for call in command.call_args_list), failure == "latest")
                    return
                release.publish(version, {root / "README.md": "ready"})
                calls = [call.args for call in command.call_args_list]
                create, = [args for args in calls if args[:3] == ("gh", "release", "create")]
                self.assertIn("--draft", create)
                self.assertEqual("--prerelease" in create, preview)
                self.assertEqual("--generate-notes" in create, preview)
                self.assertEqual(create[-5:], tuple(out / name for name in release.packages(version)))
                publish, = [args for args in calls if "PATCH" in args]
                self.assertIn("draft=false", publish)
                self.assertIn(f"prerelease={str(preview).lower()}", publish)
                self.assertEqual("make_latest=true" in publish, not preview)
                self.assertEqual(any(str(a[-1]).endswith("/releases/latest") for a in calls), not preview)
                self.assertEqual(command.call_args.args, ("git", "push", "origin", "HEAD:refs/heads/main"))
                self.assertTrue((root / "docs/SHA256SUMS.txt").read_text().startswith("previous\n"))


if __name__ == "__main__":
    unittest.main()
