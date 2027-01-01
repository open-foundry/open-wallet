# Open Wallet

Self-hosted budgeting and EUR net-worth tracking for individuals and shared households. Go + PostgreSQL, an embedded [React web UI](apps/web/), a native [iPhone companion](apps/ios/README.md) and an optional local MCP server. Inspired by [Actual Budget](https://actualbudget.org/), not a fork or a compatible sync server.

**Preview software.** Try a synthetic statement before using real data. Confirm balances against your provider. The native statement adapters use documented community layouts, not vendor certification. Native Apple builds and device tests require macOS and an iPhone. No broker passwords in Open Wallet, telemetry, trading or tax calculation.

![Overview in the dark theme: net worth with a six-month chart, monthly savings, and accounts with gains in green and debt in red](docs/screenshots/overview-dark.png)

<table>
  <tr>
    <td><img src="docs/screenshots/overview-light.png" alt="Overview in the light theme"></td>
    <td><img src="docs/screenshots/sign-in.png" alt="Sign-in screen with password and passkey options"></td>
  </tr>
  <tr>
    <td align="center">Light theme</td>
    <td align="center">Sign in with a password or a passkey</td>
  </tr>
</table>

Screenshots use synthetic demo data. The interface follows the [design language](docs/design-language.md).

## Start on a homelab

Use Docker with Compose v2 or newer. Compose pulls the published image `ghcr.io/open-foundry/open-wallet` (linux/amd64 and linux/arm64). The default app binds only to loopback; PostgreSQL is private. In the checkout:

```sh
mkdir -p -m 700 .secrets
test -s .secrets/db_password || openssl rand -hex 32 > .secrets/db_password
docker compose up -d --wait
docker compose exec app wallet bootstrap
```

Keep `.secrets` private and outside version control. Compose mounts this directory read-only in the app; store only `db_password` and the optional `eodhd_key` there. The app runs as UID 1000, so that UID must be able to traverse the directory and read the files. Do not replace the database secret after initialization. In a browser on the host, open [localhost:8080](http://localhost:8080) (a browser with secure-cookie support on localhost) and choose **First time? Use an invitation**. Use the printed one-time code within 30 minutes. Reissuing invalidates the previous code; bootstrap is disabled once registered. Choose a unique password of at least 12 characters. Keep recovery backups; there is no email service or password recovery flow.

**Passkeys:** on HTTPS (or `localhost` during development), open **Settings → Passkeys** to add Face ID, Touch ID, Windows Hello or a security key. Then use **Sign in with a passkey** on the sign-in screen. A passkey belongs to the exact hostname you used when adding it, so add one per address if you reach the wallet under several names. Your password keeps working as a fallback. Passkeys are hidden on plain HTTP, where browsers don't allow them.

For LAN/VPN, use a trusted HTTPS reverse proxy on the Docker host. Example Caddy configuration for private DNS, with Caddy's public root certificate installed on clients:

```caddy
wallet.home.arpa {
    tls internal
    reverse_proxy 127.0.0.1:8080
}
```

Restrict ingress to LAN/VPN addresses at the firewall. Never publish the raw port or forward it from a router. Use the same origin for the web UI and API. Keep cookies, request bodies, authorization headers and file uploads out of logs. Set `WALLET_PORT` to override 8080. The app follows `latest`; set `WALLET_VERSION` in `.env` (e.g. `1.2.3` or `1.2`) to pin a release. `/health` checks the database. `docker compose logs --tail=50 app` shows startup and refresh errors.

## First walkthrough

Choose System, Light or Dark on the sign-in screen or beside the page title. The preference stays in this browser. The animated investment example uses only fictional numbers, can be paused, and stays still when reduced motion is enabled.

1. **Add account**: choose cash, brokerage, standalone asset or debt. Choose a date on or before the first transaction and enter the balance *before* those transactions. Enter outstanding debt as a positive number; reports subtract it. Use separate accounts for separate currencies.
2. To try [the synthetic CSV](examples/demo.csv), create a EUR account with €10,000 on 2026-07-01. Select 2026-12-30 in the date picker. In **Imports**, select the account and file, preview and confirm. Add a €3,000 income on 2026-12-30. For this space alone, expect **€15,100 net worth and €1,100 December savings**. Add a €2,000 December budget for `Rent` to see €100 left.
3. **Budgets** reset monthly and match categories exactly. Reuse the month/category to replace a limit. **Goals** show current allocations; submitting the same goal name updates it. They earmark money without adding to net worth. The date picker changes balances and monthly flows, not the current goals or the all-dates ledger.
4. **Settings**: an installation administrator can invite other users (one use, 24 hours). Each gets a private space. Create a shared space, then add registered users as owners, editors or viewers. Owners manage access, accounts and dated ownership percentages. Editors can post entries. All members see the whole shared space; an ownership percentage does not confer access. Administrators have no automatic membership, but host administrators control the underlying database.
5. **My share** combines private balances and the applicable fraction of each accessible shared asset and liability. Enter a complete split totaling 100% per effective date in **Accounts → Ownership**. Reports use the split effective on the reporting date for balances and on the booking date for savings. Reassign current and future ownership before removing a member. Private and personal reports use Europe/Berlin by default.
6. Savings include income, interest and dividends less expenses, fees and taxes. Transfers (including debt principal), trades, opening amounts, balance adjustments and market movements are excluded. A transfer links two accounts in the same space; enter both amounts for FX. Enter trades with the **total** cash amount and fractional units. Represent fees separately. `adjust-up` raises the signed balance (reduces debt); `adjust-down` lowers it. Delete and re-enter a mistaken manual entry; for a linked transfer delete the outgoing leg. Imports can only be reversed as batches.
7. Green means positive and red means negative or losing money. The color follows net worth for the page, savings for the monthly panel, budgets left, and each account's value. Brokerage and asset accounts also show their gain: current value minus the opening balance and net transfers in. Record deposits and withdrawals as transfers so the gain stays accurate.

### Import support

Use **Accounts → Connect bank or broker** or open **Settings → Connect a brokerage or bank**. Search Settings for a provider, `sync`, `iPhone`, `MCP`, `sharing` or `news`. Select a space rather than **My share** to make changes. Owners can create an account; owners and editors can choose a provider to open Imports with its format selected. Revolut and Trade Republic use file imports, not continuous bank connections.

| Provider | Export to choose | Scope |
| --- | --- | --- |
| Revolut | Personal account → statements → CSV | Completed cash transactions; English and selected German headers |
| Scalable Capital | Broker transactions → export CSV | Cash and trades with quantity and ISIN, separate charges |
| Trade Republic | Account statement → PDF with selectable text | German/English EUR account tables; not individual contract notes |
| Other | UTF-8 CSV | Signed amounts or separate debit/credit; configurable dates, decimals, columns and delimiters |

See [format evidence, CSV mapping and limitations](internal/statement/README.md). **These are best-effort layouts, not confirmed against your regional exports.** No scans or encrypted PDFs. Only import files you trust. Up to 5 MiB and 5,000 parsed records per file. Preview uses the same parser as confirmation; raw files are not persisted. Correct rejected records in the source first. Check transfer classification, charges, skipped rows and closing differences. The comparison uses the last supplied balance on the latest included date; verify file ordering for same-day movements. Uncheck unwanted rows and preview again. A possible match stays included unless unchecked. Identical file retries are rejected per account. Undo from import history; an undo that leaves negative units is rejected.

### Automatic Scalable Capital snapshots

Optional, for **one EUR Scalable Broker portfolio per deployment**. The wallet image includes Scalable's [official Agentic Investing CLI](https://de.scalable.capital/en/agentic-investing) 1.5.1 for Linux amd64/arm64 with pinned release checksums. Once configured, the [Scalable integration](integrations/scalable/) reads overview, cash balance and holdings on startup and every six hours. It never requests transactions, places orders or uses buying power as cash.

1. In **Settings → Connect a brokerage or bank → Scalable Capital → Set up automatic sync**, create or select a **EUR brokerage** account in the intended space. For a new account without history use zero opening cash. Copy `SCALABLE_ACCOUNT_ID` from the setup instructions (visible to the owner). Everyone in that space can view the portfolio. Do not also enter the same positions or cash in another account.
2. On Scalable's website go to **Profile → Security → Agentic Investing**, enable the CLI and select read-only permissions where available. From this repository run:

   ```sh
   docker compose exec app sc login --local-read-only
   docker compose exec app sc broker portfolios
   ```

   Complete the device login **yourself** in a browser. The CLI flag is a local restriction, not a substitute for provider permissions. The session and signing key persist in the `scalable_login` Docker volume. The app and CLI now run as the same user and can both read this volume. Protect the app, Docker access and the volume.
3. Add the two IDs to your local `.env` (replace the examples). Never put passwords, authorization codes or tokens there.

   ```dotenv
   SCALABLE_ACCOUNT_ID=your-open-wallet-brokerage-uuid
   SCALABLE_PORTFOLIO_ID=your-scalable-broker-portfolio-id
   ```

4. Apply the IDs. `OFFLINE=true` prevents automatic pulls.

   ```sh
   docker compose up -d --wait
   docker compose logs --tail=10 app
   ```

   After a successful read, reload **Accounts** and check invested value, cash, individual holdings and sync time against Scalable. A snapshot replaces the account's ledger valuation from that day onward, including in personal ownership totals. Daily history keeps the last successful snapshot per local calendar day. Before the first snapshot the ledger is used. Savings and budgets still depend on separate CSV imports or manual transactions. A failed pull does not zero the portfolio. Old snapshots are flagged and remain in reports even after stopping sync.

**Renewal:** [Scalable limits sessions](https://github.com/ScalableCapital/scalable-cli/blob/v1.5.1/public-docs/automation.md) to seven days and 24 hours idle. If expired, repeat the login command, then run `docker compose restart app`. To disconnect, remove both IDs from `.env`, run `docker compose up -d --wait` and revoke CLI access in Scalable's web profile. Do not remove the database volume.

### Portfolio news

Overview and the iPhone dashboard show up to six recent English headlines for positive holdings on the selected report date. The headlines are current, not a historical archive. **My share** excludes accounts with zero ownership. News is omitted from MCP reports.

The server fetches the same public RSS feeds from MarketWatch, ETF Trends and Investing.com at startup and hourly, unless `OFFLINE=true`. It matches the last seven days of available headlines and summaries locally against tickers, broker names and common benchmarks. No portfolio identifiers or keywords are sent to news publishers. Opening an article visits the publisher directly.

Matching is best effort. For an unrecognized ISIN or ETF, search **Settings** for its symbol and add a company name or benchmark such as `MSCI World` or `S&P 500` under **Portfolio news**. Separate phrases with commas. Save an empty field to remove custom terms. Owners and editors can change keywords for the whole space.

### Pricing

To start tracking an existing portfolio without replaying purchases, set the brokerage opening balance to **cash only**, then add a `units-in` entry for each holding. Use `units-in` or `units-out` for the quantity difference on a split. These entries do not move cash. Don't also import the purchases that established the same positions.

By default the server downloads [ECB reference rates](https://www.ecb.europa.eu/stats/policy_and_exchange_rates/euro_reference_exchange_rates/html/index.en.html) on startup and at 22:00 UTC, including history on first use. `OFFLINE=true docker compose up -d` disables all scheduled network lookups. **Accounts → Price** sets a dated price, or use `FX:USD` in EUR for euros per US dollar. A manual observation wins on the same date. The latest observation on or before the date applies. Prices older than four days are marked stale. Missing inputs produce an incomplete subtotal, not a full valuation. Enter a booked EUR amount for a non-EUR cash flow to override reference conversion.

Optional [EODHD](https://eodhd.com/financial-apis/api-for-historical-data-and-volumes) daily unadjusted closes: check your subscription, exchanges, currencies, quota and license for all users of this installation first. Save the key alone in `.secrets/eodhd_key`, then run:

```sh
docker compose restart app
```

Use **Accounts → Instrument** to map each traded symbol/ISIN to a provider ticker (e.g. `SAP.XETRA`) and its quote currency. Without the key file, EODHD is disabled. At refresh the provider receives the API key and requested tickers, not user balances or quantities. Each mapping costs a call per refresh, including restarts. Unsupported symbols require manual pricing. No automatic corporate actions; do not assume split-adjusted quantities. Live coverage depends on the plan.

## AI integration

Run `make mcp` in the [dev container](#dev-container) and copy `bin/openwallet-mcp` to the AI client's Linux host. In **Settings**, choose the space and create a 30-day grant. Keep the displayed token in your client's secret store. Launch the binary as a local **stdio** MCP server with inherited environment variables:

| Name | Value |
| --- | --- |
| `WALLET_URL` | Trusted HTTPS origin, e.g. `https://wallet.home.arpa` |
| `WALLET_SPACE` | One space UUID shown in Settings |
| `WALLET_TOKEN` | Secret grant, never a password or command-line argument |
| `WALLET_DETAILS` | Optional `true` to advertise transaction history, also requires explicit permission when issuing the grant |

`worth`, `savings`, `budgets`, `goals` report on **one space**, never a personal cross-space rollup. `transactions` returns up to 50 rows per offset. No writes. Revoke grants in Settings. AI clients may transmit results, goal names and untrusted statement text to remote services. Do not enable details unless appropriate.

## Operations and development

### Dev container

Use the [dev container](.devcontainer/devcontainer.json) for all Go and web development. With Docker Compose v2 and the VS Code **Dev Containers** extension on Linux, macOS or WSL, open this folder and run **Dev Containers: Reopen in Container**. It runs `make deps build` on creation with Go 1.26, Node 24 and Poppler. In its terminal:

```sh
make test integration
go run ./cmd/server bootstrap  # first registration only
make run                       # rebuilds the web UI, then starts the server
```

Open the forwarded port 8080 and use the invitation code. After web changes, restart `make run` to embed the new UI. Run `make deps` after dependency changes and `make fmt` to format Go. `make integration` uses a temporary schema in the development database.

The [development stack](.devcontainer/compose.yaml) keeps Go and npm caches, installed web packages, the web bundle and PostgreSQL 17 data in Docker volumes across rebuilds. Only empty mount points are needed on the host. The database uses a private Unix socket, `.secrets` is masked and scheduled network lookups are off. Use synthetic data. No homelab setup or optional integrations are needed.

### Homelab operations

Run deployment commands on the host. [Compose](compose.yaml) runs only the wallet and PostgreSQL. Both integrations ship in the wallet image. When upgrading from the separate Scalable service, run `docker compose pull app && docker compose up -d --wait --remove-orphans` once to retire the old container. Keep the same Compose project name to reuse the database and login volumes. The old feed volume is no longer used and may contain private financial data. An existing `.secrets/eodhd_key` enables quotes automatically unless offline.

Back up outside the repository, using a protected destination and a separate key. Example using GnuPG with an interactive passphrase:

```sh
set -o pipefail
docker compose exec -T db pg_dump -U wallet -Fc wallet | gpg --symmetric --output wallet.dump.gpg
docker compose exec -T db createdb -U wallet wallet_restore
gpg --decrypt wallet.dump.gpg | docker compose exec -T db pg_restore --exit-on-error -U wallet -d wallet_restore
```

Check the restored accounts, transaction counts and balances before switching the app's database URL to the restored database. A dump contains password hashes and session grants; revoke restored credentials before reopening access. Preserve the secrets separately. Before upgrades, back up and test the restore, then run `docker compose pull app && docker compose up -d --wait`. Migrations run under a PostgreSQL lock. To roll back, set `WALLET_VERSION` to the previous release and restore its pre-upgrade database. `docker compose down` preserves data; **do not remove the database volume**.

### Export to CSV or Excel

Any member of a space, including viewers, can choose **Settings → Export data** to download its accounts, ownership shares, transactions, import history, budgets, goals, instruments, space prices, news keywords and broker snapshots. The download is either an Excel workbook (`.xlsx`, one sheet per table) or a ZIP with one CSV per table. Operators can export without signing in, using the space ID shown in that section:

```sh
docker compose exec -T app wallet export SPACE_ID xlsx > wallet.xlsx
docker compose exec -T app wallet export SPACE_ID csv > wallet.zip
```

Exports are for spreadsheets and archiving, not restore; use the database backup above for recovery. They contain private financial data but no passwords, grants or shared ECB rates. Amounts are numeric cells in Excel, which keeps about 15 significant digits. CSV text that starts with `=`, `+`, `-`, `@`, tab or carriage return gets a leading `'` so spreadsheet apps don't run it as a formula.

### Checks and contributions

* [API contract](api/openapi.yaml) · [Build and pair the iPhone app](apps/ios/README.md)
* [apps/android/](apps/android/) is reserved for a future Android app.
* [GitHub Actions](.github/workflows/checks.yml) runs on pushes, pull requests and manual dispatch. It detects changed areas, checks Go formatting and dependencies, builds the web app, runs Go race tests with PostgreSQL and Poppler, validates Compose, builds the image and starts an offline test wallet from it, checks the bundled Scalable CLI and builds the iPhone simulator app after Swift tests. No repository secrets or broker login are required.
* [CodeRabbit](.coderabbit.yaml) reviews pull requests with wallet-specific checks for financial calculations, auth, data loss, broker integration and database migrations.
* [Publishing a GitHub release](.github/workflows/release.yml) builds the wallet image for linux/amd64 and linux/arm64 and pushes it to `ghcr.io/open-foundry/open-wallet` with build provenance. Use a semver tag such as `v1.2.3`; the image receives that exact release tag. Stable releases are also tagged `1.2` and `latest`, prereleases only with their exact release tag. The workflow can also be dispatched manually with a branch name; this quick-release build checks out and builds that branch for both architectures without publishing an image or creating a GitHub release.
* [Git ignore rules](.gitignore) exclude local credentials, backups, generated builds and CSV/PDF statements except the synthetic demo. Review `git status` before committing; ignore rules do not protect files already tracked by Git.
* Contributions: keep the contract and clients aligned, include small synthetic regression fixtures, and never submit private statements, credentials or database dumps. Place each new provider integration in its own folder under [integrations/](integrations/) (like [integrations/scalable/](integrations/scalable/)) and each new client app under [apps/](apps/) (like [apps/web/](apps/web/) or [apps/ios/](apps/ios/)).
* [AGPL-3.0-only](LICENSE). Before serving a modified build, make the corresponding source available to network users at no cost. Set `SOURCE_URL` to its stable HTTPS URL to display it in Settings. Retain notices and review dependency and data-provider terms before distribution.
