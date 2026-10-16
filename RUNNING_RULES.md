# SmartConvert operating rules

## Processes and configuration

Go is the only public entry point and database writer. Python is stateless, authenticated, private, and has no database/payment credentials. Local defaults: Go `127.0.0.1:8090`, Python `127.0.0.1:8091`. `make dev` loads `.env` without replacing exported variables, builds Go, waits for Python, starts Go, and forwards signals. Stop both before changing the engine secret. One launcher/Go instance should operate a database at a time; PostgreSQL row updates and unique constraints additionally serialize reservations and job claims.

| Variable | Meaning |
|---|---|
| APP_ENV | `development` or `production`; production requires PostgreSQL, HTTPS, and disabled test-only functionality |
| APP_ORIGIN | Exact frontend origin, used for reset links and mutation Origin validation |
| LISTEN_ADDR | Go HTTP listen address |
| ENGINE_URL | Explicit private engine URL; local launcher rejects a non-loopback URL |
| ENGINE_SECRET | At least 32 random characters, shared by Go/Python; never commit or log |
| DATABASE_URL | SQLite path locally, or PostgreSQL DSN; passed only to Go |
| WORKERS | Durable job worker count, 1–4; default 2 |
| HIGH_CONFIDENCE | Python equivalent threshold, default 97; fixture-validated provisional heuristic |
| REVIEW_CONFIDENCE | Python review threshold, default 80 |
| EVENT_TOLERANCE_SECONDS | Maximum event time difference, default 300 seconds |
| TEST_PAYMENTS | `true` enables only the local signed test webhook; forbidden in production |
| TEST_PAYMENT_SECRET | Test webhook HMAC secret, at least 32 characters; no real provider keys |
| DEV_EMAIL_DIR | Private development mailbox directory; blank disables recovery; forbidden in production |
| POSTGRES_USER / POSTGRES_DB / POSTGRES_PASSWORD | Compose database configuration; keep password private |
| BROWSER_PATH | Existing Chrome executable for browser tests only |
| SMARTCONVERT_TEST_DATABASE | Isolated PostgreSQL database for Go concurrency tests |
| SMARTCONVERT_INTEGRATION_DATABASE | New isolated PostgreSQL database for full integration tests |

The Python HTTP client uses an eight-second timeout, four concurrent calls, no redirects, and a 15-second circuit-open period after three service failures. Go request deadline is 20 seconds; durable export jobs have a 30-second deadline. Inputs are limited to 128 KiB, 30 selections and 3 destinations; engine output is limited to 256 KiB. Preview expiry is 15 minutes. Idempotency keys are 8–128 ASCII letters, digits, hyphens or underscores; payload changes under an existing key are rejected.

No proxy header is trusted; per-IP limits use the TCP peer. Put the application behind a controlled HTTPS proxy and configure APP_ORIGIN exactly. Deploy behind authentication/abuse controls appropriate to your host; current per-peer limits intentionally do not guess client identities from arbitrary headers. Secure cookies are enabled in production. Session tokens are stored as SHA-256 hashes, expire in 24 hours, and are revoked on logout, reset, disablement or role changes. Passwords use bcrypt cost 12; public signup accepts 12–72 UTF-8 bytes and the local owner bootstrap accepts 8–72; bcrypt cannot accept more than 72.

## Roles and bootstrap

Use `scripts/bootstrap-owner.py` once with your chosen email/password. It does not ship credentials or modify the existing owner. A unique bootstrap guard prevents concurrent initial-owner creation. Users can access only their own slips, notifications and subscriptions. ADMIN cannot promote roles, publish prices, change credits or configure regional access. SUPER_ADMIN can approve those changes but cannot alter their own role/enabled status, disable or demote the original owner, or remove the final enabled super-admin. Sensitive changes record actor, request ID, before/after and timestamp.

Production startup requires the bootstrap guard to reference an enabled super-admin. The local CLI commands `export-owner --out /private/path/owner-transfer.json` and `import-owner --file /private/path/owner-transfer.json` preserve the original owner's ID and password hash. Export refuses an existing destination or pending owner credit reservations. Import requires a private regular file and refuses conflicting existing owners or super-admins. Repeat imports preserve current credentials and balances. Transfer bundles contain sensitive account data: exclude them from Git, deployment images and HTTP access; use a full database migration when other accounts or history must also be retained.

## Honest adapters and matching

Demo North, Demo South, Demo West and Demo View are fictitious fixtures. `DEMO-NORTH-START` imports three future-dated sample selections. South has a known name alias and an uncertain spelling. West offers a different totals line and cannot transfer that selection. Generated DEMO codes are compressed, signed, self-contained fixture slips; re-import verifies the same normalized rows. They are not real booking codes. Keep ENGINE_SECRET stable across restarts if old codes should remain importable.

The workspace defaults to real-bookmaker mode. Selecting Use example code explicitly switches to fictitious test adapters. Demo View has matching capability only: it displays confirmed selections, cannot import codes and cannot generate codes. Such results use status `matched`, an empty `code`, and the exact confirmed `selections`; a code result uses status `verified`. Both are saved in history. Mock results never consume real credits.

No live interface or partner credentials were supplied. Real bookmaker import/export therefore remains unavailable. Do not enable a brand merely by adding a label. A future adapter must document authorized access, regions, semantics, import/export capabilities, rate limits and verification evidence. Never collect bookmaker passwords, scrape prohibited endpoints, or fabricate successful codes. No alternative market is marked equivalent without settlement proof.

Regions default to `demo`. A super-admin can enable/disable healthy installed adapters and set allowed region identifiers. Accounts select their region in settings. Both preview and confirmation enforce the current regional configuration. These controls and the 18+ notice do not establish licensing or legal availability. The application never places bets or holds stakes.

## Credits, jobs, retries and unknown outcomes

Go grants three real batch credits on signup. Preview and review are free. Exact preview confirmation creates a durable receipt/job and reserves one allowance in the same transaction. Active unexpired subscription entitlements take precedence; otherwise an atomic conditional update reserves a free credit. Successful verified result persistence and one ledger debit commit together. Failed generation releases the reservation. Duplicate confirmation/generation/debit cannot consume another allowance. Immutable ledger events are append-only through application APIs; privileged database operators can still modify the database and require operational controls.

Mock batches reserve/debit only a separate zero-value demo ledger entry; the real balance is unchanged. Successful destinations are written independently before batch completion. Restart safely resumes deterministic mock jobs. Live jobs interrupted during generation move to `support_required`, and ambiguous provider outcomes are never retried blindly or treated as definite failure. Reservations remain visible pending an authorized provider reconciliation or audited operator resolution. No live reconciliation adapter is installed, so the application rejects live retries instead of silently guessing. Support review should begin within one hour; add a provider-specific bounded reconciliation policy before enabling any real export adapter.

Retry is available for definite failed mock destinations, preserving already verified codes. Skipped destinations are recorded distinctly. Cancellation is allowed before confirmation only. A single confirmed subset cannot be altered under an existing preview version or idempotency key.

## Prices and payment tests

Store prices as NGN kobo / USD cents. No automatic exchange conversion exists. ADMIN creates drafts; SUPER_ADMIN publishes a new version and enables the plan. A subscription snapshots the price ID, currency, amount, expiry and conversion allowance. Publishing later prices cannot rewrite that snapshot. Admin activation is an audited manual grant, not payment verification. Public checkout remains disabled.

`/api/payment/webhook` is a custom **test-only** protocol, disabled by default and forbidden in production. `X-Test-Signature` has `t=UNIX_SECONDS,v1=HEX_HMAC_SHA256`. Sign the exact bytes `timestamp + '.' + raw JSON` with TEST_PAYMENT_SECRET; accept only within ±300 seconds. Validate the stored customer, plan, amount and currency; deduplicate event IDs and reject changed payloads. Newer `paid` events activate a test subscription, refund/cancel revoke it, and failed delivery cannot undo an active payment. Stale events are recorded without overriding newer state. This does not implement any production payment provider's protocol. Browser redirects never activate entitlements.

## Email recovery and retention

Real email is unavailable. With DEV_EMAIL_DIR explicitly set in development, a reset request writes a private local message file; it sends no email. Password-reset tokens are stored hashed, expire after 20 minutes, are single-use, and revoke existing sessions. The local operator reads the development mailbox directly; no public API exposes reset links. Production refuses this development delivery adapter until a genuine email provider and security review are supplied.

Retain conversion history/receipts/ledger for 90 days by default policy, subject to the operator's obligations; retain audit/payment/price records according to the deployment's business policy. Current delivery provides the policy but no automatic deletion job: review retention manually and do not delete a referenced record while a reservation, payment dispute or support case is unresolved. Remove expired sessions/reset tokens and private development-mail files regularly. Do not store raw provider responses, bookmaker passwords, card data, or unnecessary personal details. No user-facing email verification or production recovery delivery is claimed.

## Backup and recovery

`./scripts/backup.py data/smartconvert.sqlite /private/path/new-snapshot.sqlite` makes a consistent snapshot and checks integrity. The destination must be new. Stop both services before restoring; preserve the current database separately, copy the tested snapshot into the data path with private permissions, then restart and verify account/receipt/credit counts. Do not replace a running database. PostgreSQL: use pg_dump custom format into a private directory, restore into a separate database with pg_restore, and verify before switching DATABASE_URL. Database schema initialization is versioned and transactional; only Go performs it.

## Troubleshooting

- `ENGINE_SECRET` startup error: rerun setup without deleting .env; use a new random private value only if explicitly rotating it.
- `ENGINE_UNAVAILABLE`, `ENGINE_TIMEOUT`, `ENGINE_CIRCUIT_OPEN`: inspect private engine logs, check loopback address/ports and shared secret. Preview failure never uses credit.
- `ENGINE_INVALID_RESPONSE`, `ENGINE_SCHEMA_VERSION`: restore compatible version-1 services. Do not optimistically accept malformed engine results.
- `MEANING_LOCK`: omit the mismatched item explicitly; a different line or settlement meaning cannot be approved.
- `REVIEW_REQUIRED`, `PARTIAL_CONFIRMATION_REQUIRED`: check the review boxes and confirm exact exclusions.
- `PREVIEW_EXPIRED`, `PREVIEW_CHANGED`: inspect again, then confirm a new receipt.
- `REGION_UNAVAILABLE`, `ADAPTER_DISABLED`: check account region and the super-admin's allowed region settings.
- `NO_CREDITS`: check reserved credits/active subscription; demo exports remain separate.
- `PAYMENTS_DISABLED`, `RECOVERY_UNAVAILABLE`: no live payment/email provider is configured.
- Port already in use: change LISTEN_ADDR, APP_ORIGIN and ENGINE_URL together in .env; do not terminate another project's process.

Container startup, resource settings, external HTTPS, real integrations, production database recovery and real delivery providers require host/access-specific validation. Local tests do not certify production readiness.

## Continuing with real integrations

Read [BOOKMAKER_INTEGRATIONS.md](docs/BOOKMAKER_INTEGRATIONS.md) before implementing a brand. The catalogue is an investigation list, not adapter code. Never change an unavailable entry to live merely to make it selectable. Install one authorized adapter at a time with truthful import, matching, export, region and health capabilities; require live verification before returning status `live`. Administrator availability settings cannot create capabilities. Mock and live adapters cannot share a conversion.

A destination may support matching without booking-code generation. Use `matching_capable=true`, `export_capable=false`, return confirmed selections with status `matched`, and omit any generated code. Every returned selection must match the saved server-side receipt exactly. Do not count failures, unsupported attempts or previews against the three free successes.

`make test` and `make browser-test` build the current Go binary before starting integration services. PostgreSQL tests must use newly created isolated databases. The development launcher already running on 8090/8091 must be restarted by its operator to load changed code; isolated tests do not modify that running service or its accounts.

## Expanded registry, quotas, reminders and providers

Migration `003_provider_connection_checks.sql` stores each provider's latest
sanitized connection snapshot. SUPER_ADMIN can test catalogue/authentication from
Provider access without enabling discovery. Checks never create conversions or
change balances and never certify live bookmaker support. Provider setting changes
clear the prior snapshot. Use `scripts/configure-provider.py` for hidden-input key
setup and `scripts/check-providers.py` for read-only CLI checks; see
[Provider setup](docs/PROVIDER_SETUP.md). Keys remain only in the private engine
environment. Set `*_API_ORIGIN` to your actual allowlisted app origin when needed.

`migrations/002_registry_settings.sql` adds bookmaker/provider support records, application settings, notification deduplication and future financial transaction storage. Migration versions are applied transactionally once; registry seeds use insert-on-conflict without overwriting existing configuration or accounts. The registry currently includes 104 real research brands and four fictitious fixtures. Public provider snapshots are labelled claims, never live test results. Use the super-admin dashboard to add/disable brands, refresh provider catalogues and inspect per-country support. Installed runtime capabilities remain the conversion authority.

SUPER_ADMIN can change the free allowance for **future registrations**, preview rate limits, maximum batch destinations (up to 64), and configurable in-app expiry reminder days. Existing balances are not reset. Convert-to-all resolves compatible destinations on the server, rechecks the account's region, isolates destination failures and advertises a maximum charge of one successful live **batch**. Matching-only results and demos debit zero live credits. Conversion to all does not mean one credit per bookmaker. Partial slips require explicit review and exclusion confirmation.

Reminder processing runs at startup and every minute. Three-day and one-day reminders are enabled initially; the expiry alert updates the entitlement to EXPIRED. Durable event keys suppress duplicate notifications across scheduler restarts. Live allowance exhaustion is recorded transactionally. Manual subscription activation and renewal are audited and never represented as a verified payment. Renewal uses current published terms, extends the expiry and replenishes the entitlement; pending reservations block renewal.

Provider clients read keys only in the private Python environment. Discovery is separate from live adapter acceptance. Read [INTEGRATION_RESEARCH](INTEGRATION_RESEARCH.md), [BOOKMAKER_STATUS](BOOKMAKER_STATUS.md) and [authorized adapter instructions](docs/AUTHORIZED_ADAPTERS.md). Generation timeouts are unknown outcomes and are never blindly repeated. The worker allows a separate request budget for each destination (up to 542 seconds for a maximum-size batch), still cancelling promptly during shutdown. Engine responses are bounded at 4 MiB; inputs remain bounded. Production rejects fictitious demo conversions.

Use `./scripts/setup-local.sh`, `./scripts/run-local.sh`, `./scripts/doctor.sh` and `./scripts/test-integrations.sh`. `run-local.sh --detach` manages its own launcher; `--stop` validates the PID belongs to this project; `--restart --detach` safely stops that managed launcher before restarting. Occupied ports are detected before either service is launched. No unrelated service is stopped. Existing environment files, databases and accounts are preserved.

Live payment processing, wallets, deposits, one-time checkout and automatic renewal remain inactive until a genuine provider is authorized and configured. The financial transaction schema and payment quote/provider interfaces prepare these paths; they do not simulate receipt of money. Real email delivery and jurisdiction-specific production approval remain external prerequisites.
