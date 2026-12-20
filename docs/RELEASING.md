# Desktop checks and releases

[Open Desktop CI and releases](https://github.com/ccubetez/tezos-baker/actions/workflows/desktop.yml) · [Workflow source](../.github/workflows/desktop.yml)

## Test without publishing

Push to `main`, open a pull request against `main`, or choose **Actions → Desktop CI and releases → Run workflow**. The manual run only builds and tests. The build job stores a `desktop-…` artifact for seven days. Wait for all three additional controller checks before treating it as a tested build.

- Ubuntu x86-64 runs TypeScript, formatting and frontend tests, builds the UI, checks Go modules, runs vet and tests with the race detector, then builds all packages.
- The verifier compares both macOS archives and checks file lists, modes, architectures, versions and embedded UI files. It writes SHA-256 checksums for both archives and the two Debian packages.
- Chromium exercises first launch in five languages and a simulated Temple wallet. The extracted Linux x86-64 executable runs with a temporary profile.
- Linux ARM64, macOS Intel and macOS Apple Silicon runners verify the downloads and start the packaged controller with a temporary profile. The smoke tests check local API state and clean shutdown. These tests do not cover the native window, Apple notarization or live baking.
- Manual runs and tag builds also verify the pinned Octez Signer 26.1 on Linux and request a fixture public key over its private Unix socket. A skipped socket check fails this job. No physical Ledger or signing operation is involved.

## Prepare Tezos Baker 1.0.0

The stable desktop scope is setup, monitoring and operation with a local signer on Shadownet. Mainnet and USB Ledger remain experimental. The macOS archives are universal builds without Developer ID signing or notarization. Keep these limitations visible in the guides and release notes.

Run the local checks below on Linux after the interface and Go checks. Start with a clean output directory. The final command prints the English notes and validates the future download links in memory. It does not create a tag or contact GitHub.

```sh
python3 scripts/test-release.py
python3 scripts/package.py
python3 scripts/verify-release.py
python3 scripts/verify-release.py --check
(cd release && sha256sum --check SHA256SUMS.txt)
python3 scripts/release.py --tag v1.0.0
```

For a reproducibility check, repeat the build in another clean directory with the same dependencies, toolchain and `SOURCE_DATE_EPOCH`. Compare both output directories byte for byte. Use the checksums from the actual publishing job when verifying public assets.

## Publish a version

Only exact tags in `STABLE_TAGS` in [release.py](../scripts/release.py) use the stable channel. The initial entry is `v1.0.0`. Adding a new stable tag requires a reviewed change to this list and release notes. Other new tags remain previews, even if the major version is 1 or higher.

1. Choose a new three-part version. Run `npm version X.Y.Z --no-git-tag-version` with that number. This updates both package manifests. The UI and installer read the version from `package.json`.
2. Commit those files with the release changes, merge to `main` and check that all jobs pass. Leave the download links pointing to the existing public release.
3. Check the selected channel and review the release notes. When ready to publish, push a **new** version tag matching both manifests on the tip of `main`. The last command triggers public distribution after the checks pass.

```sh
git switch main
git pull --ff-only origin main
tag="v$(node -p "require('./package.json').version")"
python3 scripts/release.py --tag "$tag"
git tag "$tag"
git push origin "refs/tags/$tag"
```

Only this repository's new version tags can reach the write job. It uses the repository token supplied by Actions. No personal token, wallet, signing keys or Apple credentials are needed. Keep `main` at the tagged commit until publication completes.

The job prepares the updated documentation locally, verifies the tag, creates a draft and uploads the tested files. It checks the channel and all five SHA-256 digests before publishing. For stable releases it also requests the GitHub **Latest** label and confirms the release ID. It verifies the public URLs and digests before updating the README buttons, translations and checksum history on `main` by fast-forward.

## Verify the public update

1. Check the release page, stable label, five assets and SHA-256 digests. Download the packages through the public URLs in the translated guides.
2. Use a disposable 0.3.2 profile with previews disabled. Select **Updates → Check now**. Confirm that 1.0.0 is offered and its download reaches **Package verified**. Check cancellation before testing installation. Repeat with the local 0.3.3 build.
3. Stop all services, approve the installation and reopen the same profile. Check version, network, address, theme, signer selection and signing history. Verify that 1.0.0 does not offer itself as an update. Perform the test on each target platform without a funded account.

## If a job fails

- Retry a transient failure with **Re-run failed jobs**. Changing the code requires a fresh version and tag. Do not move an existing release tag.
- If a draft exists, check the uploaded files and the job log before taking further action. The script refuses to overwrite an existing draft or release.
- If the release is public and the documentation push fails, keep the same assets. Compare the public checksums with the tested artifact, then update the links and checksum history on the current branch through the repository's normal review process.
- For local checks, run `python3 scripts/test-release.py` and `python3 scripts/release.py`. In a clean build directory on Linux, run `python3 scripts/verify-release.py` after packaging and use `--check` to verify the existing manifest. Local checks do not publish anything.
