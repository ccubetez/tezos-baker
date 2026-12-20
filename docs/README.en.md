# Tezos Baker

**English** · [Español](README.es.md) · [Français](README.fr.md) · [日本語](README.ja.md) · [Русский](README.ru.md)

**[Download Tezos Baker 0.3.2](https://github.com/ccubetez/tezos-baker/releases/tag/v0.3.2)**

[macOS (.zip)](https://github.com/ccubetez/tezos-baker/releases/download/v0.3.2/Tezos-Baker-0.3.2-macOS.zip) · [Linux x86-64 (.deb)](https://github.com/ccubetez/tezos-baker/releases/download/v0.3.2/tezos-baker_0.3.2_amd64.deb) · [Linux ARM64 (.deb)](https://github.com/ccubetez/tezos-baker/releases/download/v0.3.2/tezos-baker_0.3.2_arm64.deb) · [SHA-256 checksums](https://github.com/ccubetez/tezos-baker/releases/download/v0.3.2/SHA256SUMS.txt)

**Tezos Baker helps you run your own Tezos validator on macOS or Linux, even if you’ve never written code.** Tezos calls a validator a *baker*. When the network selects your baker, it can propose a block or confirm a block proposed by another baker.

The app runs Octez, the Tezos software, on your computer. The setup wizard checks your existing configuration, shows you what to do next and tells you when to wait for the network.

This guide covers **Tezos Baker 1.0.0**. The links above show which release you’ll download. If you have an older version, check the minimum version listed for each feature.

![Choose between setting up a local baker and monitoring an existing one](screenshots/welcome-en.png)

> **Start with Shadownet**, the default test network. **Mainnet and Ledger support are experimental.** Mainnet uses real XTZ. We have not tested the full workflow with real funds or verified signing on a physical Ledger.

## Install the app

Download the package for your computer above and verify its SHA-256 checksum before opening it. GitHub’s **Code → Download ZIP** contains the [source code](#build-from-source).

| System | Package | Installation |
| --- | --- | --- |
| macOS 14 or later, Apple Silicon or Intel | `Tezos-Baker-0.3.2-macOS.zip` or [.tar.gz](https://github.com/ccubetez/tezos-baker/releases/download/v0.3.2/Tezos-Baker-0.3.2-macOS.tar.gz) | Extract the archive and move Tezos Baker to Applications. This build has no Apple Developer ID signature or notarization. |
| Debian or Ubuntu, x86-64 | `tezos-baker_0.3.2_amd64.deb` | Open with your system package installer. |
| Debian or Ubuntu, ARM64 | `tezos-baker_0.3.2_arm64.deb` | Open with your system package installer. |

For a manual update, choose **Stop and quit** in the old version first. Keep your existing data directory. From 0.2.6, you can also use [Updates](#updates).

**The first time you open the app**, choose your language before selecting a setup mode. You can change it later in the top bar.

## Choose a setup mode

- **Set up a local baker** starts the wizard. You can try the first two steps without a wallet.
- **I already run a baker** lets you monitor a public address. Your current baker can stay online. Monitoring does not import signing keys, sign operations or transfer signing history.

## Ledger hardware signer

**From 0.3.3** · Experimental. We have not tested this feature on a physical Ledger. Start on Shadownet. Use these instructions for the key and signer at steps 5 and 6. Password storage and automatic signing at login apply only to keys on this computer.

This version recognizes Nano X, Nano S Plus, Stax and Flex with Tezos Baking 2.x and a USB-enabled Octez build. Ledger’s main chain stays set to Mainnet even on Shadownet, which uses a separate signing history. **Only one baking path can be authorized at a time.** Switching to Mainnet never overwrites a Shadownet authorization, or vice versa.

Before connecting or checking the Ledger, stop the baker and signer and finish any pending operations in Temple. The app closes the idle wallet session automatically. If switching from a local key, keep your backup, disable automatic signing and forget the saved signer password in Settings.

1. Connect **one Ledger by USB**. Enter the PIN only on the device and open **Tezos Baking**. At step 5 or under **Baker**, choose **Connect Ledger**. The private key stays on the device. Never enter a recovery phrase in Tezos Baker.
2. Verify the full `tz1` address on the Ledger and the network and path in the app. Use a dedicated Ed25519 key at `m/44'/1729'/2'/0'` for Shadownet or `m/44'/1729'/1'/0'` for Mainnet. Stop any other signer for this delegate. Check the box and choose **Authorize baking on Ledger** or **Use Ledger** if already authorized. Confirm any prompt on the device only if the details match. Never reset its signing history (high water marks).
3. Keep your delegate address. Use Temple to assign the public key if needed, manage the account and vote on protocol upgrades. Wait until your node reports that exact key as active. Select **Check Ledger**, then **Start baker** when the other checks pass.
4. Keep Tezos Baking open. A USB disconnect stops signing. Reconnect the same device, repeat the check and restart manually. Never run two signers for one delegate.

## Automatic setup

**Requires 0.2.0 or later.** For an older build, follow all seven steps below.

1. Select **Shadownet** and **Set up a local baker**. Check the download size, then click **Set up and sync** to install missing Octez components and start the node. The app offers a snapshot only for a new database and keeps existing data. On macOS, missing Homebrew libraries need separate approval.
2. Complete **steps 3–5** below. You approve operations in Temple and create a separate local key. Wait for the network to activate it and for the app to confirm your stake and sync status.
3. Choose your Liquidity Baking vote and confirm that no other baker can sign for this delegate. Mainnet requires an additional confirmation. Click **Start baker** once. The app starts or reuses the DAL node and local signer, checks readiness again and starts the baker. Enter the local key password in the system prompt if requested.

If the snapshot check fails, choose **Sync without a snapshot**. This can take longer.

With a configured profile, **Start baker** can start and sync a stopped node first. Launch approval expires after 8 minutes or on cancellation or interruption. If time runs out, the node keeps syncing. Click again when ready.

## Unlock the local signer

**From 0.2.1**, go to **Settings → Signer unlock** for the current profile. Use the password you set when creating the local consensus key. Never enter your Temple password here.

- **Enter password** is the default. You enter it each time the signer starts.
- **Touch ID** on a compatible Mac asks for a fingerprint before the app reads the saved password from Keychain. The consensus key stays in its encrypted Octez file.
- **Automatic** retrieves the password from macOS Keychain or Linux Secret Service. Only use this on a trusted computer. Someone with access to your unlocked session may be able to start signing.

To save the password, select Touch ID or Automatic, click **Remember after verification** and start the signer. Enter the password in the system dialog. The app saves it only after the signer confirms the correct public key. Keep a separate backup.

**Forget password** disables baking at login and keeps the key and signing history. If deletion fails, unlock the keyring and click **Retry deletion**. To end an active session, stop the baker and signer.

### Start baking at login

1. Enable **Open at login** and start the baker with automatic unlock. Wait for it to be running.
2. In Settings, check the network, delegate, consensus key and Liquidity Baking vote. Confirm that no other baker can sign for this delegate. Mainnet requires extra confirmation.
3. Click **Enable baking at login**. At login the app makes one attempt, allowing 8 minutes for all checks. A manual stop, cancellation or **Stop and quit** disables baking at login. After a failure or sleep, check the status before starting again.

## Run your first test baker

1. **Computer.** Connect power and check available storage. Choose a data folder, install Octez and install the baker services. On macOS, the installer may ask for Homebrew libraries.
2. **Tezos node.** A verified snapshot can speed up the first sync. If you have an existing database, start the node normally. Wait for the app to confirm synchronization.
3. **Account.** Use a separate test account in the Temple extension for Chrome. Check that the wallet and the app both show Shadownet. Connect Temple or enter your public address. Use **Get test XTZ** if needed. If the account is unregistered, delegate to your own address in Temple and wait for the app to show an active delegate.
4. **Stake.** Compare your own stake and baking power with the minimums shown in the app. If necessary, review and confirm the stake operation in Temple. Leave some XTZ available for fees.
5. **Consensus key.** Create a separate local key. Compare the public key in the app with the one in the wallet request before authorizing it. If the assignment is pending, wait for the network to activate it. The countdown is an estimate. You only need to assign the key once.
6. **Services.** Choose **Start DAL** to start the data availability node. Once it has connections, choose **Unlock signer**. If prompted, enter the password for your local consensus key in the system dialog.
7. **Start baking.** Make sure no other baker can sign for the same delegate. Select **Start baker**, review your Liquidity Baking vote and confirm. The app waits for both Baker and Accuser to report startup and checks the node and signer again.

**Never enter your wallet seed phrase or private key in Tezos Baker.** Keep the delegate address in your wallet. Do not send XTZ to the consensus key address. Always check the account, network and operation before approving a wallet request.

## Check that your baker is participating

**Baker is running** confirms process startup. Network assignments can take time. Open **Baker → Address activity** and look for a new attestation at a block level higher than the one you saw when you started the baker.

If a service stops, choose **Open log**. Note the service name, exit code or signal, and the hint shown in the app. Keep the signing history intact. Avoid sharing full logs, passwords or wallet files.

Keep the computer powered and online. Baking Mode helps prevent idle sleep. Closing a laptop lid may interrupt the node. Choose **Stop and quit** to stop all managed services.

## Dashboard and rewards

**From 0.2.2**, open **Overview**. The simple view shows the next known assignment, attestations and DAL participation. Switch to the advanced view to inspect services, recent events and the running baker’s Liquidity Baking vote. CPU and memory charts cover the whole computer and reset when you quit the app.

**Reward history is off by default.** Enabling it lets the app send the delegate’s public address to TzKT for this network. You can turn it off in Overview or Settings. The baker can run without this feature.

Choose 24 hours, 7 days or 30 days. Each cycle counts when it ends. The chart shows gross rewards before payouts to delegators. It excludes other stakers’ shares, transaction fees and penalties. If no cycle ended during that period, the total is zero.

## Events and notifications

**From 0.3.2**, open **Events** for the selected network and baker. The bell opens your local notifications.

1. **Calendar** shows duties assigned in the next 16 blocks and the ends of the cycle and voting period. Times are estimates in your time zone. A backup round is a chance to produce a block if needed.
2. **Notifications** keeps a local history. To get desktop alerts, open **Settings** in Events, enable **Desktop notifications**, choose event types and select **Send test**. Keep the app running. The low-space warning starts at 10 GiB of free disk space or less.
3. **Daily report** shows today or yesterday. Uptime covers the time the app observed the baker. A dash means data is unavailable. Rewards count toward the day the cycle ends. Rewards and delegator data use their separate TzKT permissions.
4. Set a **Payout reminder** once or every 1, 7, 14 or 30 days. Open **Payouts** to review amounts. The reminder never transfers funds.

When a protocol activation is scheduled, check whether your installed Octez version supports it. If compatibility is unknown, open **Updates** to check available versions. A new Octez release alone does not confirm compatibility.

## Earnings and reward history

**From 0.2.8**, open **Earnings** and select 7, 30 or 60 days. The page uses the same TzKT permission as Overview. Choose a completed cycle to see the breakdown of gross rewards and participation in assigned attestation slots.

For each cycle, the app divides rewards on your own stake by your stake in that cycle. It adds these percentages without compounding or annualizing them. Missed rewards for blocks, attestations and DAL include external stakers’ shares and appear separately.

Select **Export CSV** to save this period. The file includes the network, public baker address, cycle end times in UTC and amounts in mutez (1 XTZ = 1,000,000 mutez).

## Delegators and stakers

**From 0.3.0**, open **Delegators**. Select **Load participants** to allow the app to send your baker’s public address to TzKT for this network. This permission is separate from earnings and payouts. While the app is running and the node is synced, it checks for updates every 15 minutes.

The list supports up to 30,000 addresses returned by TzKT, including empty accounts. Only positive balances count towards the total. Funds pending unstaking are excluded. The displayed block marks the start of the query. These observations are separate from payout calculations for completed cycles. Turning off requests leaves existing records on this computer.

Choose 7, 30 or 60 days. History starts with the first successful snapshot on this computer. An address can appear in both the delegator and staker lists, but the total counts it once. Select an address to see balances and payment history. The app can only show payments recorded on this computer. The amount due may include amounts reserved for pending payments.

**CSV** exports all current and former participants in the local history, even if you filtered the table. To review a transfer, open **Payouts**. Browsing the list and exporting a file require no signature.

## Protocol governance

**From 0.3.1**, open **Governance** after your node syncs. Check the period, estimated time left and your voting power at the start of the period. Viewing requires no wallet. The Liquidity Baking setting works separately.

1. Check your network and delegate address. Signing requires an eligible active `tz1` delegate on protocol 026 and Temple for Chrome. Watch-only mode disables signing.
2. During **Proposal**, select **Support** for an existing proposal. Review each proposal separately. During **Exploration** and **Promotion**, you can vote once per period. Choose **Yes**, **No** or **Abstain**, then **Review vote**. Abstaining counts toward quorum without affecting the yes percentage. Voting is closed during **Cooldown** and **Adoption**.
3. Match the full protocol hash to the developers’ announcement. Check the network, delegate, period and choice. Select **Continue to Temple** and use the delegate account. Mainnet requires extra confirmation. Voting transfers no XTZ. Cancel if the request differs or you cannot verify what you are signing.
4. Back in **Governance**, select **Refresh** and look for **Recorded on-chain**. If the result is uncertain, check the operation hash on the selected network before trying again. **Clear attempt** removes only the local record and cannot undo a vote.

[Tezos voting rules](https://octez.tezos.com/docs/active/voting.html)

## External staking and fees

**From 0.2.3**, open **Baker → External staking** after the node syncs. External staking is optional during setup. New bakers can leave it closed. Closing it later does not block delegation or return funds already staked by others.

1. Check the active settings and any pending changes. To accept external stake, select **Edit → Public**. Choose a limit as a multiple of your own stake and the percentage of external stakers’ **rewards** you keep. Check the estimated remaining capacity.
2. Select **Review in Temple**. In Chrome, verify the network, delegate account and both values. Expect a single `set_delegate_parameters` transaction of **0 XTZ to the same account**, plus a network fee. Mainnet requires extra confirmation. Never enter your recovery phrase in the app.
3. After approval, check the activation cycle reported by your local node. The previous settings apply until then.

The **delegation fee** is stored locally. The dashboard shows gross rewards before payouts. Changing the fee does not submit an operation.

## Delegator payouts

**From 0.2.4**, Tezos Baker can calculate payouts automatically for completed cycles. **You approve each batch in Temple.** The Tezos protocol distributes staking rewards separately. Try the workflow on Shadownet first.

1. With a synced node and an active delegate, open **Payouts**. Save the delegation fee here or under **Baker** (0–100%, up to two decimals). Enter 0% explicitly if you charge no fee. The current rate applies to every new calculation, including older cycles. Recorded amounts stay fixed.
2. **Check previous payments first.** Back up your profile before migrating. The local ledger cannot detect payments made with other apps or on another computer. Choose the first unpaid cycle. The default is the last completed cycle and you can start up to 60 cycles back.
3. Set the **Minimum payout** (default 1 XTZ). Smaller amounts carry over per recipient. Grant separate permission to share the baker’s public address and payout operation hashes with TzKT for this network and select **Enable calculation**.
4. Check **Accruals** for a cycle and **Outstanding** for accumulated amounts. The app splits delegation rewards in proportion to delegated balances at the cycle snapshot, including the baker’s own liquid share. It deducts your fee from each external share. KT1 contracts require manual payment outside the app. Keep separate records for them.
5. Select **Review payouts**. Check the network, source, each recipient and amount, and the total for up to 40 recipients. Confirm these amounts have not already been paid. Choose **Open Temple**, then verify the same details in Chrome before signing with the delegate’s wallet. No consensus key is needed. Leave funds for network fees and possible account allocation costs. Mainnet requires extra confirmation.
6. In **Payout history**, wait for **Paid**. **Submitted** means Temple returned a hash. The app checks the operation against TzKT and your local node. To export a whole table, click **CSV** and choose a folder. Amounts are in mutez (1 XTZ = 1,000,000 mutez).

**If the result is uncertain, do not resend.** Keep calculation enabled for verification. Check outstanding requests, Temple history and the selected network. If the hash is missing, enter only the hash for this exact batch. A known hash must be verified, even if the payment failed.

Only a batch without a hash can be unlocked manually. Wait at least ten minutes after the request. Close all open requests and independently verify that no payment went through. Only then tick the checkbox, enter `NOT_PAID` and select **Unlock batch**. Time alone never unlocks the batch. An incorrect unlock can cause a duplicate payment.

## Watchdog and Telegram

**From 0.2.5**, open **Watchdog** on the selected network. Monitoring is off by default.

1. Enable **Monitoring** to see service problems, missed attestations, low disk space and payouts ready for review.
2. Enable **Automatic recovery** if you want the app to restart a failed DAL node or a stalled Tezos node after checking network progress. This alone never authorizes signing.
3. To resume baking, first start the baker with automatic unlock for the local signer. Check that no other baker can sign for this delegate, including after a reboot. Choose **Allow for this session**. Mainnet requires extra confirmation. Manually stopping the baker or quitting revokes this permission. If recovery is blocked, check the log and preserve the signing history.

### Receive alerts in a private Telegram chat

1. Send `/newbot` to [@BotFather](https://t.me/BotFather). Open your new bot and press **Start**.
2. Your private **Chat ID** is your numeric Telegram user ID. To find it in [Telegram Desktop](https://desktop.telegram.org/), go to **Settings → Advanced → Export Telegram data**. Select only your account information and JSON. Open `result.json` locally and copy `user_id` under `personal_information`. Keep the export private.
3. Under **Watchdog → Connect Telegram**, enter the bot token and chat ID. Approve storing them and sending alerts for this network. Choose **Test and save** and check that the message arrived in your chat. Keep the token out of browser URLs, screenshots and other bots.

Keep **Monitoring** on for automatic alerts. The app stores both values in macOS Keychain or Linux Secret Service. Telegram receives the network and alert text. It cannot control the baker or authorize a payout. The app cannot send alerts when you quit, the computer sleeps or the connection is down.

## Updates

**From 0.2.6**, open **Updates** in the sidebar. Each network profile has its own settings. The app itself is shared across profiles.

1. Select **Check now** or enable **Check daily** to check GitHub Releases on startup and every 24 hours while the app runs. Leave **Include preview releases** off to receive stable releases only. You can enable background downloads separately.
2. Select **Download** if needed. Once the package passes verification, finish any pending Temple operation and stop the baker and node. Select **Install…**, check the version and confirm. On Linux, approve the system prompt. Quit and reopen Tezos Baker from Finder or the applications menu. If manual installation is required, use **Show package** before quitting.
3. Choose **Update Octez** or enable **Update Octez automatically**. This only updates the copy managed by the active profile while its services are stopped. Tezos Baker versions 0.2.6–1.0.0 support Octez 26.1. Each app version specifies which Octez release it supports. External installations are left alone.

The app compares the package SHA-256 with GitHub’s release metadata and the release’s `SHA256SUMS.txt`. Both come from the same repository and provide no independent publisher signature. The macOS build has no Apple Developer ID signature. After updating, check the installed versions and start the node when ready.

## Diagnostics

**From 0.2.7**, open **Diagnostics** in the sidebar. Checks run at startup, every 30 seconds and after an Octez update, even with Watchdog off.

1. Select **Check now** to refresh the results. If an attestation was missed, a service issue seen at the same time is a clue. It may have a different cause.
2. Where available, select **Fix automatically**, review the action and confirm. The app can retry a Tezos or DAL node that stopped unexpectedly or restore sleep prevention under your existing settings. It respects manual stops. Diagnostics never starts the baker or grants permission to sign. Set up [Watchdog](#watchdog-and-telegram) separately for unattended recovery.
3. Choose **Save report** and select a folder. The JSON file stays on your computer. It excludes wallet addresses, keys, passwords, file paths and raw logs. Review it before sharing.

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
