# Reconciliation of both supplied prompts

The authoritative sources are the existing `MASTER_PROMPT.md`, the pasted hybrid architecture update preserved in `ARCHITECTURE_UPDATE.md`, and the user's explicit instruction to implement, run locally, push to the designated GitHub repository and add the project to the portfolio. No earlier unpublished master prompt was available; requirements from an unknown earlier document are not claimed.

The app retains the product name SmartConvert and the local directory `Documents/smartconvert`. The user-confirmed private GitHub repository is `miikese/smartconvert`, renamed from SmileConvert.

| Requirement | Implementation and proof |
|---|---|
| Purposeful hybrid architecture | Go public app, private authenticated FastAPI, vanilla frontend; real integration/readiness checks |
| Accounts and USER/ADMIN/SUPER_ADMIN | Bcrypt, cookie sessions, CSRF, ownership, role boundaries, one-time bootstrap and last-owner protection; Go/integration tests |
| Three successful real conversions | Transactional reservation/settlement and unique ledger events; concurrent SQLite/PostgreSQL tests; demo ledger remains separate |
| Subscriptions and pricing | Independently configured integer NGN/USD prices, drafts/approval/versioning, immutable purchased quote, audited manual grants/status changes; Go/integration/browser checks |
| Normalization and matching | Unicode/accent/case handling, verified fixture aliases, RapidFuzz, event time, competition, protected qualifiers and orientation; Python tests and golden negative fixtures |
| Meaning preservation | Period, market, side, exact line and settlement locks in Python and independently in Go review validation; test coverage |
| Confidence/explanations | Per-selection scores, field differences and human-readable explanations; response schema and review UI |
| Partial/ambiguous conversion | Exact saved preview, separate review flags, explicit exclusions, revalidation before generation and saved receipt; API/browser tests |
| Convert to all | All eligible destinations with independent results, fixed fan-out bounds and verified peers preserved on retry |
| Market alternatives | Separate suggestions contract reserved; no unproven cross-family alternative offered. No real adapter equivalence is claimed |
| Seven football market families | Canonical fixture round trips for 1X2, double chance, DNB, totals, BTTS, Asian and European handicaps; tested mock semantics only |
| Optional future ML | Protocol hook only; no model/service added, no ML scoring claimed |
| Three bookmaker adapters | Demo North/South/West are fictitious, explicitly mocked, stateless and re-importable; no real endpoints fabricated |
| Adapter health/regions | Health/capabilities exposed to Go; observations persisted; super-admin approved per-adapter region rules enforced at preview and confirmation |
| Responsive UX and themes | Home, workspace/review/results, accounts/history/settings, pricing, updates, admin/super-admin, keyboard focus and reduced-motion behavior; real desktop/mobile Chrome checks |
| Notifications/email readiness | Persistent private in-app notifications and outbox; explicit development-only mailbox provider/reset flow; actual email unavailable |
| Payment readiness | Disabled default provider, test provider and custom signed test webhook; quote mismatch, deduplication, replay, ordering and refund checks; actual processing unavailable |
| Database | One Go-owned schema/migration with PostgreSQL and SQLite dialect binding; full mock workflow verified on both databases |
| Versioned internal contracts | Strict Pydantic requests/responses, checked OpenAPI snapshot, strict Go response decoding and wrong-version/malformed/timeout tests |
| Security | No arbitrary provider URLs accepted; private configured engine only; request limits, bounded concurrency, no redirects, circuit breaker, rate limits, CSRF and headers |
| Setup/operation | Python venv, pinned dependencies and Go modules; setup script, one-command startup, readiness, signal cleanup; README/RUNNING_RULES and deployment examples |
| Responsible operation | Explicit 18+ and responsible-gambling notices; app does not place bets or store bookmaker login credentials |
| Backup/restore | SQLite snapshot/restore integrity tested; PostgreSQL backup instructions supplied; no production restore claim |
| Genuine real integrations | Unavailable because no documented authorized export access was supplied. Do not represent mock codes as live |

The pasted update mentions normalizing abbreviations including U21. The unified master explicitly preserves identity-bearing qualifiers. Implementation keeps U21/Women/B/reserves intact; it does not strip them to inflate fuzzy scores. Where the brief asks for alternatives, the stronger meaning-preservation rule applies: no different line, outcome, period or unsupported settlement convention can become a faithful conversion simply because a user approves it.

Phases 1–6 are delivered as a tested local mock-backed MVP, with production deployment and genuine external integrations requiring their own host/access validation. Phase 7 remains unavailable until authorized interfaces exist. The retention policy is documented; automatic archival/deletion and an external email provider remain future operational work. An actual payment provider, user email verification, live bookmaker adapters and provider-specific reconciliation are not implemented or claimed.
