# Tezos Baker

**English** · [Español](README.es.md) · [Français](README.fr.md) · [日本語](README.ja.md) · [Русский](README.ru.md)

**Tezos Baker helps you run your own Tezos validator on macOS or Linux, even if you’ve never written code.** Tezos calls a validator a *baker*. When the network selects your baker, it can propose a block or confirm a block proposed by another baker.

The app runs Octez, the Tezos software, on your computer. The setup wizard checks your existing configuration, shows you what to do next and tells you when to wait for the network.

![Choose between setting up a local baker and monitoring an existing one](screenshots/welcome-en.png)

> **Start with Shadownet.** This is the default test network. Mainnet support in version 0.1.9 is experimental. Mainnet uses real XTZ. This build has not been tested end to end with real funds.

## Install the app

**Downloaded the ZIP from GitHub?** It contains the source code. Follow [Build from source](#build-from-source) to create the app. If you already have a packaged copy of version 0.1.9, continue below.

Choose the file for your operating system and verify its [SHA-256 checksum](SHA256SUMS.txt) before opening it.

| System | Package | Installation |
| --- | --- | --- |
| macOS 14 or later, Apple Silicon or Intel | `Tezos-Baker-0.1.9-macOS.zip` or `.tar.gz` | Extract the archive and move Tezos Baker to Applications. This build has no Apple Developer ID signature or notarization. |
| Debian or Ubuntu, x86-64 | `tezos-baker_0.1.9_amd64.deb` | Open with your system package installer. |
| Debian or Ubuntu, ARM64 | `tezos-baker_0.1.9_arm64.deb` | Open with your system package installer. |

For an update, choose **Stop and quit** in the old version first. Keep your existing data directory. You can switch between English, Spanish, French, Japanese and Russian in the app.

## Choose a setup mode

- **Set up a local baker** starts the wizard. You can try the first two steps without a wallet.
- **I already run a baker** lets you monitor a public address. Your current baker can stay online. Monitoring does not import signing keys, sign operations or transfer signing history.

## Run your first test baker

1. **Computer.** Connect power and check available storage. Choose a data folder, install Octez and install the baker services. On macOS, the installer may ask for Homebrew libraries.
2. **Tezos node.** A verified snapshot can speed up the first sync. If you have an existing database, start the node normally. Wait for the app to confirm synchronization.
3. **Account.** Use a separate test account in the Temple extension for Chrome. Check that the wallet and the app both show Shadownet. Connect Temple or enter your public address. Use **Get test XTZ** if needed. If the account is unregistered, delegate to your own address in Temple and wait for the app to show an active delegate.
4. **Stake.** Compare your own stake and baking power with the minimums shown in the app. If necessary, review and confirm the stake operation in Temple. Leave some XTZ available for fees.
5. **Consensus key.** Create a separate local key. Compare the public key in the app with the one in the wallet request before authorizing it. If the assignment is pending, wait for the network to activate it. The countdown is an estimate. You only need to assign the key once.
6. **Services.** Choose **Start DAL** to start the data availability node. Once it has connections, choose **Unlock signer**. Enter the password for your local consensus key in the system prompt.
7. **Start baking.** Make sure no other baker can sign for the same delegate. Select **Start baker**, review your Liquidity Baking vote and confirm. The app waits for both Baker and Accuser to report startup and checks the node and signer again.

**Never enter your wallet seed phrase or private key in Tezos Baker.** Keep the delegate address in your wallet. Do not send XTZ to the consensus key address. Always check the account, network and operation before approving a wallet request.

## Check that your baker is participating

**Baker is running** confirms process startup. Network assignments can take time. Open **Baker → Address activity** and look for a new attestation at a block level higher than the one you saw when you started the baker.

If a service stops, choose **Open log**. Note the service name, exit code or signal, and the hint shown in the app. Keep the signing history intact. Avoid sharing full logs, passwords or wallet files.

Keep the computer powered and online. Baking Mode helps prevent idle sleep. Closing a laptop lid may interrupt the node. Choose **Stop and quit** to stop all managed services.

## Already running a validator elsewhere?

Use monitoring mode first. This version does not migrate an active baker. Two bakers signing for the same delegate can trigger penalties. Read the [Octez instructions](https://octez.tezos.com/docs/introduction/howtorun.html) before planning a move.

## Build from source

The project uses Go 1.27.5, Node.js 24 and Python 3. Linux packaging also requires `dpkg-deb`. The desktop window uses WebKitGTK on Linux and Cocoa with WKWebView on macOS.

Open a terminal in the project folder. Run `npm run build` after installing the dependencies and before running Go commands. It creates `ui/dist`, which Go embeds in the app.

```sh
npm ci
npm run check
npm test
npm run build
go mod verify
go test -buildvcs=false ./...
python3 scripts/package.py --target macos
# For Debian packages, use --target linux instead.
```

Packages are written to `release/`. See the [third-party notices](../THIRD_PARTY_NOTICES.txt). The [detailed guide](GUIDE.ru.md), [platform requirements](PLATFORMS.md) and [test notes](TESTS.md) are available in Russian.

[← Project overview](../README.md)
