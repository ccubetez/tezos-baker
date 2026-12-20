# Tezos Baker

[English](docs/README.en.md) · [Español](docs/README.es.md) · [Français](docs/README.fr.md) · [日本語](docs/README.ja.md) · [Русский](docs/README.ru.md)

**Run your own Tezos validator on macOS or Linux.** Tezos Baker is a desktop app for people who want to participate in the Tezos network, even if they’ve never written code.

[![Download Tezos Baker 0.3.2 for macOS 14+ (Apple Silicon + Intel · ZIP)](docs/buttons/macos.svg)](https://github.com/ccubetez/tezos-baker/releases/download/v0.3.2/Tezos-Baker-0.3.2-macOS.zip) [![Download Tezos Baker 0.3.2 for Linux x86-64 (Debian / Ubuntu · DEB)](docs/buttons/linux-amd64.svg)](https://github.com/ccubetez/tezos-baker/releases/download/v0.3.2/tezos-baker_0.3.2_amd64.deb) [![Download Tezos Baker 0.3.2 for Linux ARM64 (Debian / Ubuntu · DEB)](docs/buttons/linux-arm64.svg)](https://github.com/ccubetez/tezos-baker/releases/download/v0.3.2/tezos-baker_0.3.2_arm64.deb)

[Release 0.3.2](https://github.com/ccubetez/tezos-baker/releases/tag/v0.3.2) · [SHA-256 checksums](https://github.com/ccubetez/tezos-baker/releases/download/v0.3.2/SHA256SUMS.txt) · [Installation](docs/README.en.md#install-the-app)

This guide covers **Tezos Baker 1.0.0**. The download links show the published version. Check the version next to each feature if you’re using an earlier build.

**On macOS**, the app has no Apple Developer ID signature or notarization. Verify the download source and SHA-256 checksum before opening the archive. Keep macOS security protections enabled.

Tezos calls a validator a *baker*. Your baker proposes blocks and confirms other bakers’ blocks when the network assigns it a turn. The app runs the node and baking services on your computer and guides you through setup.

> **Start on Shadownet**, the default test network. **Mainnet and Ledger support are experimental.** Mainnet uses real XTZ. We have not tested the full workflow with real funds or verified signing on a physical Ledger. Never enter your wallet recovery phrase or private key in Tezos Baker. Only one baker may sign for a delegate at a time.

On first launch, choose **English, Español, Français, 日本語 or Русский** before setup. You can change the language later in the top bar. The app remembers your choice.

![Tezos Baker on Shadownet with options to set up a local baker or monitor an existing one](docs/screenshots/welcome-en.png)

## Choose how to start

- **Try it without a wallet.** Select **Set up a local baker** and follow the first two steps. The app checks your computer, installs Octez and shows your node’s progress as it syncs with the network.
- **Run a test baker.** Follow the [seven setup steps](docs/README.en.md#run-your-first-test-baker) with a separate test account in the Temple browser extension. The wizard checks your stake, guides you through creating a local consensus key and shows when the network activates it. You decide when to start baking.
- **Monitor an existing baker.** Select **I already run a baker** and enter its public address. You can keep your current baker online while you check its activity. Monitoring leaves your signing keys in place.

## Automatic setup and one-click launch

**From 0.2.0**, review the download plan to install missing Octez components and start syncing. Confirm wallet operations in Temple and set up a dedicated consensus key. Once the key is active and the node is ready, **Start baker** starts the data availability node (DAL), signer and baker in sequence. [Walk through automatic setup](docs/README.en.md#automatic-setup).

**From 0.2.1**, you can [unlock the local signer](docs/README.en.md#unlock-the-local-signer) with Touch ID on a compatible Mac or let the app retrieve the password from your system keyring. Manual entry remains the default. Starting the baker at login requires separate approval.

## See what your baker is doing

The dashboard shows your node’s block height, network height, sync speed and disk usage. After startup, open **Baker → Address activity** to check for a new attestation, the record that your baker confirmed a block. Your first assignment can take time.

**From 0.2.2**, use the simple view to check upcoming assignments and participation. Switch to the advanced view for service details, the current Liquidity Baking vote and CPU and memory history for this session. [Reward history](docs/README.en.md#dashboard-and-rewards) is optional. Enabling it sends the delegate’s public address to TzKT for the selected network.

**From 0.2.3**, [configure external staking and fees](docs/README.en.md#external-staking-and-fees) under **Baker**. You can keep external staking closed or choose a limit and your share of external stakers’ rewards. Review changes in Temple. You can save a separate delegation fee locally.

**From 0.2.4**, open [Payouts](docs/README.en.md#delegator-payouts) to calculate delegation rewards for completed cycles. Select the first unpaid cycle, allow TzKT to receive your baker address and payout hashes for this network, then review each batch in Temple for Chrome. **Transfers always require your approval.** Check any previous payments made outside Tezos Baker to avoid paying twice. Payout tests used a simulated wallet.

**From 0.2.5**, [Watchdog](docs/README.en.md#watchdog-and-telegram) can monitor the local node and baker, recover services after a failure and send optional Telegram alerts. Start with monitoring on Shadownet. Resuming signing requires separate permission for the current session. A sleeping or powered-off computer cannot send alerts.

## Keep Tezos Baker and Octez up to date

**From 0.2.6**, open [Updates](docs/README.en.md#updates) to check GitHub Releases or enable daily checks and background downloads. You approve each app installation. A separate switch lets Tezos Baker update its own copy of Octez when services are stopped. Versions 0.2.6–1.0.0 support upgrading to Octez 26.1. The updater never stops a running baker or resumes signing. To receive stable releases only, leave **Include preview releases** off.

## Find and fix a problem

**From 0.2.7**, [Diagnostics](docs/README.en.md#diagnostics) checks the selected network and your local services at startup, every 30 seconds and after an Octez update. If a node stops unexpectedly, review the suggested fix and confirm a retry when available. Diagnostics never starts signing. You can save a local report without wallet addresses, keys or raw logs.

## Review rewards by cycle

**From 0.2.8**, open [Earnings](docs/README.en.md#earnings-and-reward-history) to review the last 7, 30 or 60 days. Select a completed cycle to see gross rewards before delegator payouts, the return on your own stake and attestation participation. You can export the period as CSV. Earnings uses the same optional TzKT access as Overview.

## See who delegates and stakes

**From 0.3.0**, open [Delegators](docs/README.en.md#delegators-and-stakers) to search by address, see who both delegates and stakes, and check remaining staking capacity. After you allow TzKT access for this network and baker address, the app builds a balance history on your computer. You can compare up to 60 days of observations and export a CSV. Payout details come from your local records.

**From 0.3.1**, open [Governance](docs/README.en.md#protocol-governance) to follow protocol proposals, voting power and results through your local node. Eligible `tz1` delegates on protocol 026 can support a listed proposal or cast a ballot with explicit confirmation in Temple. Start on Shadownet. If the wallet shows only raw bytes, cancel the request.

## Plan ahead and review your day

**From 0.3.2**, open [Events](docs/README.en.md#events-and-notifications) to see upcoming duties, cycle boundaries and voting deadlines. When the network schedules an upgrade, check whether your version of Octez supports it. Review today’s or yesterday’s activity, choose which alerts appear on your desktop and set a reminder to review payouts. Reminders never transfer funds.

## Use a Ledger for baking

**From 0.3.3**, [use a Ledger](docs/README.en.md#ledger-hardware-signer) to sign blocks and attestations. This option is experimental and has not been tested on physical hardware. Start on Shadownet. Connect one Ledger by USB, open **Tezos Baking** and select **Connect Ledger** at step 5. The device authorizes one baking path at a time. Switching networks leaves that authorization unchanged. Your wallet still handles account management and governance. If the Ledger disconnects, signing stops and you must restart it manually.

## About this repository

Find ready-to-install packages in [Releases](https://github.com/ccubetez/tezos-baker/releases/). GitHub’s **Code → Download ZIP** gives you the source code. To build the app yourself, follow the [build instructions](docs/README.en.md#build-from-source).

[Build checks and releases](docs/RELEASING.md) · [Third-party notices](THIRD_PARTY_NOTICES.txt) · [Test notes in Russian](docs/TESTS.md) · [Detailed guide in Russian](docs/GUIDE.ru.md)
