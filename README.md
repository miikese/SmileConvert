# SmartConvert

A booking-slip translation workspace built with **Go + Python + vanilla HTML/CSS/JavaScript**. Inspect → compare → confirm → export. Go owns accounts, authorization, subscriptions, credit accounting, notifications and the database. Private FastAPI performs semantic matching and fixture adapter operations.

**SmartConvert converts betting booking codes and selections. The working integrations are fictitious test bookmakers. No real bookmaker export, live payment processing, or real email delivery is configured.** A matching-only destination returns the confirmed selections without a code. Generated fixture codes always start with `DEMO-`, can be imported again, and are verified against the chosen selections. The application never places bets.

![SmartConvert local interface](docs/preview.png)

## Run locally

Prerequisites: Linux or macOS, Go 1.26+, Python 3.12+ with `venv`/pip. The local mock engine needs no paid API or partner account.

```sh
git clone https://github.com/miikese/SmileConvert.git
cd SmileConvert
./scripts/setup-local.sh
./scripts/run-local.sh
```

Open **http://localhost:8090**. The workspace opens in **Real bookmakers** mode, where unverified brands cannot be selected. Register your own account, open Workspace, select **Use example code** to explicitly enter test mode, and compare Demo South and Demo West. Demo South contains a spelling difference requiring review. Demo West deliberately changes a totals line: that item is blocked. Demo View exercises the matched-selections fallback without generating a code. Explicitly confirm excluded selections before exporting a partial slip.

`make dev` starts both services, waits for engine readiness, forwards termination, and stops both when either exits. Use `.venv/bin/python scripts/dev.py --detach` for a detached local run; private logs and the launcher PID live in `.runtime/`. Stop the launcher with `kill "$(cat .runtime/pid)"` only after verifying that it is your running `scripts/dev.py` process. Local ports are 8090 (Go) and 8091 (private Python); they do not replace other projects running on 8080.

Create the first super-admin without a bundled/default password:

```sh
.venv/bin/python scripts/bootstrap-owner.py
```

Passwords are read privately and sent through stdin. The local bootstrap accepts 8–72 UTF-8 bytes; public signup requires 12–72. Bootstrap cannot replace an existing owner. ADMIN can support ordinary users, draft plans, and send in-app announcements. SUPER_ADMIN approves role changes, credit adjustments, published prices, manual subscriptions and regional adapter controls. No API can remove the final enabled super-admin or change the acting administrator's own access.

## Architecture

```mermaid
flowchart LR
  UI[HTML / CSS / JavaScript] --> Go[Go public application]
  Go -->|authenticated internal v1 API| Python[Private FastAPI engine]
  Go --> DB[(PostgreSQL production / SQLite local)]
  Python --> Demo[Fictitious fixture adapters]
```

There are two application processes, one authoritative schema, no Redis, and no message broker. Python receives no database or payment credentials. Go uses versioned migrations, bounded database connections, two durable job workers by default, same-origin cookie sessions, CSRF checks, password hashing with bcrypt cost 12, request limits, peer/account rate limits, and security headers. Exact monetary values use integer minor units; NGN and USD are configured independently. Existing subscriptions keep the purchased price ID and amount.

A saved preview expires after 15 minutes. Confirmation references its exact hash, rechecks availability, validates the server-stored candidate meanings, and records selected/excluded items and reviewed ambiguities. Deterministic demo generation is idempotent and verified by re-import. Retry preserves verified destination results. An unknown real provider outcome retains its reservation and moves to support instead of automatically creating another code; no real reconciliation adapter is currently installed.

Matching uses verified fixture aliases and RapidFuzz. Protected team qualifiers (Women, U21, B, reserves), home/away orientation, sport, competition, event time, period, market, outcome side, exact decimal lines and settlement meaning are checked before acceptance. Scores are provisional compatibility heuristics, not predictions or probabilities. Altered lines cannot be approved as equivalent. No cross-family alternative market is offered without proof of settlement equivalence; the results contract reserves a separate alternatives array.

## Credits and payments

New accounts receive three **successful real conversion batches**, not three destinations. Confirmation reserves one eligible allowance atomically; a verified result at any destination finalizes one debit in the same transaction as the saved batch result. Definite failure releases the reservation. Preview, cancellation, and unresolved review do not debit a credit. Demo exports use a separate ledger and never consume a real allowance or activate a paid plan.

Paid checkout is disabled. A disabled provider interface, local test provider and signed **test-only** webhook exercise quote validation, event deduplication, replay limits, ordering, failure and refund handling. Manual administrative subscription grants are clearly identified separately from payments. There is no Stripe/Paystack/Flutterwave or other production provider implementation.

## Verify

```sh
make test                 # Go race tests, Python tests, real Go→Python integration
make browser-test         # Installed Chrome: BROWSER_PATH may override its path
SMARTCONVERT_TEST_DATABASE='postgres://user:password@127.0.0.1:5432/isolated_test?sslmode=disable' make test-postgres
# Use a NEW isolated database for the full PostgreSQL integration run:
SMARTCONVERT_INTEGRATION_DATABASE='postgres://user:password@127.0.0.1:5432/isolated_integration?sslmode=disable' .venv/bin/python scripts/integration.py
```

Integration/browser checks create temporary accounts and services in an isolated SQLite database by default. Never point a test at production. Browser checks use the existing Chrome executable, not an additional browser download. [Delivery evidence](docs/DELIVERY_REPORT.md) distinguishes tested features from mocked, unavailable and unverified capabilities.

## Production preparation

Set private `ENGINE_SECRET`, `POSTGRES_PASSWORD`, and exact HTTPS `APP_ORIGIN` in the ignored `.env`; URL-encode special characters in the database password when used in a DSN. Then `docker compose up --build -d` builds Go, private Python, and PostgreSQL. Publish only Go through an HTTPS reverse proxy; Python and PostgreSQL have no published ports. Production mode refuses SQLite, test payments, and the development mailbox. Do not publish port 8091 or a development configuration.

Production startup also requires an enabled original owner with the super-admin role. To preserve an existing owner, build the application and run `bin/smartconvert export-owner --out /private/path/owner-transfer.json` against the source database. Copy that private file securely to the destination host, then run `bin/smartconvert import-owner --file /private/path/owner-transfer.json` with the destination database configuration before starting production. Import preserves the account ID and password hash, and repeat imports cannot reset the balance. The transfer file contains sensitive account data, requires private permissions, and must stay outside source control and deployment images. This transfers the owner only; use a full database migration to preserve other accounts and history.

Compose includes health checks, persistence, restart policy, a migration-before-serving path, non-root application users, process shutdown and conservative resource ceilings. These ceilings are configuration defaults, not measured production capacity. Container builds and HTTPS deployment require separate host validation; this local delivery does not claim production deployment. `deploy/smartconvert.service` is a single-host process-manager example; adjust paths and install dependencies before use.

Back up SQLite with `scripts/backup.py source.sqlite new-snapshot.sqlite`. For PostgreSQL use `docker compose exec -T db pg_dump -U smartconvert -Fc smartconvert > backup.dump` into a private directory, and restore into a separate database with `pg_restore` before considering replacement. Preserve the engine secret to keep generated mock codes importable. See [RUNNING_RULES](RUNNING_RULES.md) for recovery, retention, security boundaries and operation.

The preserved requirements are [MASTER_PROMPT.md](MASTER_PROMPT.md) and [the supplied architecture update](docs/ARCHITECTURE_UPDATE.md). [Requirements coverage](docs/REQUIREMENTS.md) records their reconciliation and verification.

## Current requirements and bookmaker access

The existing project was found and preserved; no file-format or currency conversion features were added. **Convert** calls the authenticated Go API, which calls the private Python engine; confirmation records your review, queues a durable job, and saves its results to history. Code-capable destinations return re-import-verified booking codes. Matching-only destinations return the exact confirmed candidates with no code. Go independently rejects changed output selections.

Football.com, Bet9ja, SportyBet, 1xBet, BetKing, MSport, Betway and Bet365 are listed individually as **unavailable**. A super-admin cannot enable an uninstalled brand. `XB979957` has not been retrieved or converted; using it with Football.com returns `ADAPTER_UNAVAILABLE` and consumes no allowance. There is no authorized live adapter to enable today.

[Bookmaker investigation and access requirements](docs/BOOKMAKER_INTEGRATIONS.md) records primary sources and the exact remaining prerequisites. [Requirements audit](docs/CURRENT_REQUIREMENTS.md) distinguishes implemented business features from external blockers. Source goes to the private `miikese/SmileConvert` repository; account databases, credentials and owner-transfer bundles remain private.

## Provider setup and connection checks

The super-admin's **Provider access** cards include provider documentation,
private key setup instructions, and **Test API connection**. Catalogue and
authentication results, checked time, and sanitized quota values are saved for
review. Missing keys, rejected credentials, quota/rate limits, environment/domain
configuration problems and unavailable endpoints are shown separately. Testing
never creates a booking code, enables live support, or debits a conversion credit.

```sh
.venv/bin/python scripts/configure-provider.py --provider betrelay --environment sandbox
.venv/bin/python scripts/check-providers.py
```

The first command prompts privately for your account-issued key and updates ignored
`.env` with restricted permissions. Restart the services afterwards. No API account
or paid plan is acquired automatically. [Provider setup](docs/PROVIDER_SETUP.md)
explains the key and live-verification steps. A connection check is separate from
the independent bookmaker acceptance process.

## Expanded multi-provider platform

The latest requirements are preserved in [EXPANSION_MASTER_PROMPT.md](docs/EXPANSION_MASTER_PROMPT.md). The database registry includes **104 real-brand research records plus four fictitious demo adapters**, with separate country/provider capability records. Admins can search the registry, configure providers, manage usage limits and reminders, edit plan terms and renew manual entitlements. Future registrations initially receive three successful live batch credits; a super-admin can change that limit without resetting existing balances. Convert-to-all resolves compatible destinations on the server and displays its maximum charge before confirmation. Demos and matched-selection-only output use no live credits.

Run `./scripts/doctor.sh` for private configuration and port diagnostics, or `./scripts/test-integrations.sh` for local verification. Existing services are preserved if configured ports are occupied. `./scripts/run-local.sh --detach`, `--stop` and `--restart --detach` manage only this project's launcher.

[Research](INTEGRATION_RESEARCH.md), [bookmaker status](BOOKMAKER_STATUS.md), [authorized integration instructions](docs/AUTHORIZED_ADAPTERS.md) and [delivery report](docs/EXPANSION_REPORT.md) distinguish implemented local functionality from external access blockers. BetRelay, Betloy and MyBetCode API clients are provided, but **no bookmaker has been independently verified live in this delivery**. Provider success JSON, public listings and sandbox data never enable a bookmaker automatically. Configure authorized gateway access and run the explicit live verifier before advertising support. Live payments and real email remain inactive.
