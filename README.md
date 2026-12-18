# Tezos Baker

[English](docs/README.en.md) · [Español](docs/README.es.md) · [Français](docs/README.fr.md) · [日本語](docs/README.ja.md) · [Русский](docs/README.ru.md)

**Run your own Tezos validator on macOS or Linux.** Tezos Baker is a desktop app for people who want to participate in the Tezos network, even if they’ve never written code.

In Tezos, a validator is called a *baker*. When the network selects your baker, it can propose a new block or confirm a block proposed by another baker. The app runs the Tezos software on your computer and guides you through setup one step at a time.

[Get started](docs/README.en.md#install-the-app) · [Follow the seven setup steps](docs/README.en.md#run-your-first-test-baker) · [Build from source](docs/README.en.md#build-from-source)

![Tezos Baker on Shadownet with options to set up a local baker or monitor an existing one](docs/screenshots/welcome-en.png)

## Choose how to start

- **Try it without a wallet.** Select **Set up a local baker** and follow the first two steps. The app checks your computer, installs Octez and shows your node’s progress as it syncs with the network.
- **Run a test baker.** Continue with a separate test account in the Temple browser extension. The wizard checks your stake, guides you through creating a local consensus key and shows when the network activates it. You decide when to start baking.
- **Monitor an existing baker.** Select **I already run a baker** and enter its public address. You can keep your current baker online while you check its activity. Monitoring leaves your signing keys in place.

## See what your baker is doing

The dashboard shows your node’s block height, network height, sync speed and disk usage. After startup, open **Baker → Address activity** to check for a new attestation, the record that your baker confirmed a block. Your first assignment can take time.

> **Start on Shadownet**, the default test network. Mainnet support in version 0.1.9 is experimental and has not been tested end to end with real funds. Never enter your wallet recovery phrase or private key in the app. Make sure only one baker can sign for a given delegate.

## About this repository

GitHub’s **Code → Download ZIP** gives you the source code. To create a macOS app or a Debian or Ubuntu package, follow the [build instructions](docs/README.en.md#build-from-source). If you already have a packaged copy, see [installation](docs/README.en.md#install-the-app) and [checksums](docs/SHA256SUMS.txt).

[Third-party notices](THIRD_PARTY_NOTICES.txt) · [Test notes in Russian](docs/TESTS.md) · [Detailed guide in Russian](docs/GUIDE.ru.md)
