# Desktop checks and releases

[Open Desktop CI and releases](https://github.com/ccubetez/tezos-baker/actions/workflows/desktop.yml) · [Workflow source](../.github/workflows/desktop.yml)

## Test without publishing

Push to `main`, open a pull request against `main`, or choose **Actions → Desktop CI and releases → Run workflow**. The manual run only builds and tests. The build job stores a `desktop-…` artifact for seven days. Wait for all three additional controller checks before treating it as a tested build.

- Ubuntu x86-64 runs TypeScript, formatting and frontend tests, builds the UI, checks Go modules, runs vet and tests with the race detector, then builds all packages.
- The verifier compares both macOS archives and checks file lists, modes, architectures, versions and embedded UI files. It writes SHA-256 checksums for both archives and the two Debian packages.
- Chromium exercises first launch in five languages and a simulated Temple wallet. The extracted Linux x86-64 executable runs with a temporary profile.
- Linux ARM64, macOS Intel and macOS Apple Silicon runners verify the downloads and start the packaged controller with a temporary profile. The smoke tests check local API state and clean shutdown. These tests do not cover the native window, Apple notarization or live baking.

## Publish a new pre-release

1. Choose a new three-part version. Run `npm version X.Y.Z --no-git-tag-version` with that number. This updates both package manifests. The UI and installer read the version from `package.json`.
2. Commit those files with the release changes, merge to `main` and check that all jobs pass. Leave the download links pointing to the existing public release.
3. On the current tip of `main`, push a **new** version tag matching both manifests. The following commands publish a public pre-release once the tests pass.

```sh
git switch main
git pull --ff-only origin main
tag="v$(node -p "require('./package.json').version")"
python3 scripts/release.py --tag "$tag"
git tag "$tag"
git push origin "refs/tags/$tag"
```

Only this repository's new version tags can reach the write job. It uses the repository token supplied by Actions. No personal token, wallet, signing keys or Apple credentials are needed. Keep `main` at the tagged commit until publication completes.

The job prepares the updated documentation locally, verifies the tag, creates a draft with generated notes and uploads the tested files. It checks all five SHA-256 digests before making the pre-release public. It checks the public download URLs and digests again before pushing the README buttons, translations and checksum history to `main` by fast-forward. Only the documentation commit changes the public download links.

## If a job fails

- Retry a transient failure with **Re-run failed jobs**. Changing the code requires a fresh version and tag. Do not move an existing release tag.
- If a draft exists, check the uploaded files and the job log before taking further action. The script refuses to overwrite an existing draft or release.
- If the release is public and the documentation push fails, keep the same assets. Compare the public checksums with the tested artifact, then update the links and checksum history on the current branch through the repository's normal review process.
- For local checks, run `python3 scripts/test-release.py` and `python3 scripts/release.py`. In a clean build directory on Linux, run `python3 scripts/verify-release.py` after packaging and use `--check` to verify the existing manifest. Local checks do not publish anything.
