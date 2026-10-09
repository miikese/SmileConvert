# SmartConvert — unified master development prompt

Build SmartConvert as a trustworthy booking-slip translation product with a purposeful Go + Python architecture. Preserve the supplied requirements: accounts, USER/ADMIN/SUPER_ADMIN roles, three free successful conversions, subscriptions, admin-controlled NGN/USD pricing, notifications, dashboards, payment readiness, conversion history, and genuine bookmaker integrations where authorized access exists.

The distinctive experience is **inspect → compare → confirm → export**. Users should understand exactly what transfers, what needs review, and what cannot transfer. Never silently alter a selection or disguise a mock result as a real bookmaker code. This product translates slips; it does not place bets or promise profits.

This document merges the two supplied architecture updates. If an earlier master prompt contains additional requirements, reconcile them explicitly before implementation; do not claim to have preserved requirements that were never supplied.

## 1. Architecture and ownership

```text
Browser: HTML / CSS / JavaScript
          |
Go: public HTTP application, auth, orchestration, billing, database writes
          | authenticated /internal/v1 API
Python: private FastAPI matching engine and bookmaker adapters
          |
Authorized bookmaker interfaces / clearly labeled local mock fixtures

Go --> PostgreSQL (production) / SQLite (optional local development)
```

Use one repository, two application processes, and one authoritative database. Go is the only public application entry point and the only database writer. Python has no database credentials and persists no authoritative user, billing, or conversion state. Go serves the frontend and owns durable jobs, notification delivery state, and adapter-health records. Python performs normalization, matching, and adapter operations requested by Go.

Prefer Go's standard HTTP library, FastAPI/Pydantic, RapidFuzz, and vanilla JavaScript. Pin supported dependency versions at implementation time. No Kubernetes, Redis, message broker, ML service, or extra microservices are required for the initial product. Use a small Go worker pool backed by durable database jobs when asynchronous processing is needed.

## 2. Product identity and screens

Create a clear, original interface inspired by a translation workspace: slip selections are the primary objects, destination results are comparable columns, and differences are visible before confirmation. Use restrained ink/navy, warm white, and a teal accent, with accessible contrast in light and dark themes. Do not build a gambling dashboard full of flashing odds, invented bookmaker logos, or claims about winnings.

Provide these complete screens:

- Homepage explaining the process, free allowance, supported adapter statuses, and limitations.
- Converter with source bookmaker, booking code, one destination or all eligible destinations, and example input in explicitly labeled demo mode.
- Review workspace showing original and proposed selections side by side, event details, market meaning, match explanations, and missing selections.
- Results with per-destination export status, copyable valid codes, an explicit demo label for mock codes, and retry of eligible failed destinations.
- Registration, login, account settings, credits, subscription status, and searchable conversion history.
- NGN/USD pricing with explicit billing period and plan terms; no implied foreign-exchange conversion.
- In-app notification center and separate admin/super-admin dashboards.

Support keyboard navigation, visible focus, semantic controls, mobile layouts, reduced motion, loading states, empty states, expired previews, and service outages. Status must use text and icons as well as color. Frontend labels explain user decisions rather than backend implementation details.

## 3. Accounts, permissions, and notifications

Implement registration, login, logout, password hashing with Argon2id or a justified supported alternative, and secure session expiry/revocation. Prefer server-side sessions in HttpOnly cookies; use Secure cookies for HTTPS production and CSRF protection for mutations. Never store authentication secrets in browser local storage.

Enforce permissions on the server and resource ownership on every route:

- USER: own conversions, history, notifications, and subscription.
- ADMIN: permitted user support, plan/price drafts, regional adapter settings, health inspection, and announcements; no promotion to SUPER_ADMIN.
- SUPER_ADMIN: administrator grants/revocations and approval of sensitive configuration. Prevent removal of the final super-admin.

Use an explicit one-time bootstrap command; never ship default admin passwords. Audit role changes, credit adjustments, price publication, and adapter configuration with actor, timestamp, request ID, and before/after values. Limit password attempts per account/IP and avoid account-enumeration responses. Define account recovery through an email-provider interface, with a development-only implementation clearly disabled in production until a real delivery provider is configured.

Notifications begin in-app. Use an email-ready interface and a durable outbox owned by Go; do not claim real email delivery when using the development adapter.

## 4. Three free conversions: precise, race-safe accounting

A new user receives three **successful conversion batches**. A batch is one source slip and its chosen destinations, including convert-to-all. A batch consumes at most one free credit.

A success requires a valid destination booking code for at least one destination, preserving all selections or preserving a partial subset that the user explicitly confirmed. Previewing, matching alone, failed attempts, cancellations before generation, and unconfirmed ambiguous results consume no credit. Purely mock results use a separate demo ledger and never consume a real allowance or pretend to activate a paid subscription.

After the user confirms the exact preview version, atomically reserve one eligible credit before dispatch. Finalize the reservation and persist the confirmed successful result in one Go database transaction. Release it on definite failure. Do not keep a database transaction open during network requests.

Implement idempotency at batch creation, confirmation, destination generation, and ledger debit. A repeated request with the same key and payload returns the existing operation; a changed payload with the same key is rejected. Unique database constraints must prevent duplicate debits. A user with one remaining credit cannot launch two independently billable batches concurrently.

If a provider times out after possibly creating a code, mark that destination `outcome_unknown` and reconcile through the adapter's supported retrieval/idempotency mechanism. Do not blindly retry generation or assume failure. Keep the reservation bounded through documented reconciliation; unresolved cases must reach an auditable support state rather than silently expiring into duplicate work. Retry of failed destinations in an already charged batch does not debit another credit.

Record immutable grant/reserve/release/debit/adjust events. Paid plans use configured entitlements enforced through the same centralized authorization layer. Tests must prove these rules across concurrency, retries, and restarts.

## 5. Python matching engine: meaning before similarity

Create a canonical slip schema covering sport, competition, teams/participants, team qualifiers, UTC event start, home/away orientation, event ID provenance, period, market family, outcome side, exact line, settlement rules, bookmaker-native selection IDs, source odds, and timestamps.

Normalize Unicode, accents, case, whitespace, and verified aliases. **Preserve women/men, youth age groups, reserve/B teams, and other identity-bearing qualifiers.** Do not remove U21 or Women to improve fuzzy scores. Compare sport, competition, participant identity, event timing, and orientation before considering candidates equivalent. Respect postponements, timezone conversion, and ambiguous rematches; a nearby start time alone is insufficient.

Use RapidFuzz for name similarity, verified alias tables for known correspondences, and explicit deterministic feature scores. A 0–100 match score is a heuristic compatibility score, not a probability of a result or a betting recommendation. Keep configurable high/review/reject thresholds and a minimum separation from the second-best candidate. Establish defaults using fixtures and label them provisional until validated.

A high name score cannot override a mismatch in market family, period, outcome side, line, or settlement rules. Represent lines with exact decimal strings, including negative signs and quarter lines; avoid binary floating-point comparisons. Preserve full-time versus extra-time scope, push/void behavior, and Asian versus European handicaps. Start with thoroughly tested football pre-match markets such as 1X2, Double Chance, DNB, totals, BTTS, and supported handicaps; advertise each only after implementation and tests.

Only propose an equivalent market if its settlement semantics are proven equivalent for that adapter pair. Keep suggestions separate from accepted matches. Different lines or outcome sides are non-equivalent, even if a user clicks an approval button. Users may explicitly omit unsupported items to create a partial slip, but the product must not label altered selections as faithful conversion.

Each selection result includes original selection, candidate, decision (`equivalent`, `review_required`, `unavailable`, or `non_equivalent`), score components, matched/mismatched fields, human-readable explanation, and adapter provenance. Missing essential semantics require review or rejection, never optimistic inference. Preserve an optional future ML interface without implementing an ML dependency initially.

## 6. Distinctive SmartConvert experience

- **Selection Passport:** each row carries its original meaning, proposed destination meaning, explanation, and a visible unresolved-difference list.
- **Destination Matrix:** compare destinations by selection coverage, review requirements, supported markets, adapter health, and final code status. Odds differences are informational; do not rank by promised profit.
- **Meaning Lock:** prevent automatic acceptance when a semantic invariant differs, regardless of confidence score.
- **Review Receipt:** store the exact preview version, chosen subset, reviewed ambiguities, user confirmation, and timestamp; show which selections were excluded.
- **Honest Availability:** distinguish a working mock, verified live adapter, disabled adapter, and unavailable integration throughout the UI.

These are presentation and workflow features around the core engine, not additional services. Explain them in ordinary language in the product.

## 7. Workflow, contracts, and failure handling

Separate **analyze/preview** from **confirm/generate**. Never create destination codes during preview. Revalidate event/market availability and preview expiry at confirmation. Treat selections accepted by the user as server-stored references; never trust client-supplied match scores or unvalidated bookmaker identifiers.

Use versioned OpenAPI/JSON Schema contracts under `contracts/`, shared fixture examples, strict input/output validation, UTC timestamps, exact decimals, and stable error codes. Suggested Python operations: import source slip, preview matches, generate a confirmed destination slip, query supported generation status, and inspect adapter health. Go maps internal errors to useful public responses without leaking secrets or provider internals.

Bind Python to loopback locally or an isolated internal container network in production; do not publish its port. Require service authentication outside explicitly configured isolated development mode. Use authenticated HTTPS/mTLS or a properly managed shared-secret mechanism where transport boundaries require it; keep credentials outside source control and logs.

Propagate request, batch, and destination IDs. Apply request/body/selection limits, total deadlines, per-adapter timeouts, bounded fan-out, cancellation, circuit-breaker behavior, and limited retries of operations proven safe to repeat. A failure in one destination must not erase another destination's verified result. Treat Python-down, malformed responses, unsupported schema versions, and unknown provider outcomes as distinct states.

## 8. Bookmaker adapters and honest integration

Begin with two or three clearly fictitious local adapters and deterministic fixture codes. Use names such as `Demo North`, `Demo South`, and `Demo West`, with codes visibly prefixed `DEMO-`. Give them realistic alias/market differences and intentional unsupported cases. Support importing and inspecting the generated mock code within the mock adapter so round-trip semantics can be tested.

Each adapter exposes capabilities, `parse_code`, `normalize`, `find_candidates`, `generate_code`, and `health_check`; expose status retrieval/idempotent generation only when genuinely supported. Distinguish import-only from export-capable adapters. Health can be degraded independently of `mock/live/unavailable/disabled` status.

Before a real adapter becomes live, document its authorized interface, access/terms requirements, supported regions, import/export capabilities, tested markets, constraints, rate limits, and verification date. No invented endpoints, fabricated real booking codes, prohibited scraping, or reverse-engineered private APIs. If no authorized code-generation interface exists, show export unavailable and provide a clearly labeled review summary rather than a fake code. Do not request or store users' bookmaker passwords; partner API credentials, if legitimately required, belong in deployment secrets.

Real conversion is verified by re-importing the generated slip when supported or another documented authoritative confirmation mechanism. Keep verification status visible; an unverified generation response is not automatically a proven successful conversion.

## 9. Database, pricing, and payment readiness

Use PostgreSQL as the production source of truth with versioned migrations. SQLite is optional for local convenience through the same repository interfaces and shared domain model; use explicit dialect differences where needed. Test concurrency rules against PostgreSQL, not only SQLite.

Core records: users, sessions, roles, plans, versioned prices, subscriptions, credit ledger/reservations, conversion batches, destinations/items, review receipts, jobs, notifications/outbox, adapter configuration/health, admin audit log, and payment events. Add foreign keys, unique idempotency constraints, ownership checks, UTC timestamps, and a documented retention policy. Avoid storing unnecessary personal information or sensitive raw provider responses.

Store money as integer minor units with explicit currency and billing period. Administrators set NGN and USD prices independently. Preserve the subscribed price version and define when changes apply; never silently change an existing agreement. Clearly label sample prices as development data, with paid checkout disabled until actual plans and a provider are configured.

Define a payment-provider interface, disabled production default, development stub, and test webhook adapter. Verify signatures using the configured provider's documented method over the required raw payload, validate amount/currency/customer/plan, enforce replay protection, and deduplicate provider events. A browser redirect cannot activate a subscription. Handle out-of-order, duplicate, failed, refunded, and cancelled events according to explicit entitlement rules. Do not claim real payment processing or actual provider support until authorized setup and tests are complete.

## 10. Security and responsible operation

Validate booking codes and bookmaker IDs; configure an allowed provider-host list to prevent arbitrary outbound URLs/SSRF. Apply server-enforced authorization, CSRF protection, security headers, explicit trusted-proxy configuration, least-privilege database access, and redacted structured logs. Prefer same-origin frontend requests; configure CORS narrowly if a separate origin is actually required.

Provide responsible-gambling information and a configurable age/region policy; the supplied product brief requests an 18+ notice. Do not assume that notice alone establishes legal availability. Give administrators regional enablement controls without treating them as a complete licensing/compliance system. The application does not place bets, hold stakes, or store bookmaker login credentials.

## 11. Repository and inexpensive operation

```text
cmd/smartconvert/          Go server and worker entry point
internal/                 Auth, domain, repositories, billing, orchestration
engine/smartconvert/      Python service, matching, schemas, adapters
contracts/                Internal API schemas and examples
migrations/               Versioned database migrations
web/                      HTML, CSS, JavaScript
tests/fixtures/           Shared slip fixtures and golden cases
scripts/                  Setup, development startup, verification
deploy/                   Containers and single-host configuration
README.md
RUNNING_RULES.md
.env.example
```

Provide `./scripts/setup-dev.sh`, `make dev`, and `make test` with the same documented behavior. Setup uses a Python virtual environment and pinned dependencies, Go modules, database initialization, and clear prerequisite checks. Development startup runs both services, waits for readiness, forwards signals, and stops both on exit. The basic mock pipeline requires no paid API, provider account, or real payment keys.

Provide a production-capable Docker Compose configuration with Go, private Python, and PostgreSQL; publish only the Go application port and terminate HTTPS at a configured reverse proxy or platform. Include liveness/readiness checks, restart behavior, graceful shutdown, resource limits appropriate to measured usage, migration-before-serving, persistence, and backup/restore instructions. Document a lightweight single-host process-manager alternative. Never claim production readiness from configuration files alone.

README documents architecture, requirements, setup for both languages, operation, tests, mock/live limitations, and deployment. RUNNING_RULES documents environment variables, ports, bootstrap, ledger semantics, retry/reconciliation rules, regional controls, recovery, and troubleshooting. Keep secrets out of source and logs.

## 12. Evidence, phases, and acceptance

Implement incrementally. At each phase, run the relevant checks and fix failures before continuing. Report the completed phase without requiring conversational approval for routine authorized implementation. Pause only for missing required access, a destructive decision, or an explicit user instruction.

1. **Foundation:** repository, contracts, schema/migrations, config, both health endpoints, one-command local startup. Prove an authenticated Go-to-Python round trip immediately.
2. **Accounts and entitlements:** auth, server permissions, bootstrap, plans/prices, three-credit ledger, audit records, and concurrent-reservation tests.
3. **Mock engine:** canonical normalization, matching, explanations, three mock adapters, preview/generation separation, contract validation, and round-trip semantic verification.
4. **User experience:** mobile converter, Destination Matrix, review confirmation, results, persisted history, themes, and real loading/error states.
5. **Administration:** user support, role boundaries, versioned pricing, adapter/region controls, health history, and in-app notifications.
6. **Payment readiness and operation:** disabled live payments, verified test webhook path, deployment configuration, documentation, backup/restore test, and full integration suite.
7. **Real adapters:** one authorized integration at a time. If access is unavailable, leave its status unavailable and deliver the tested mock-backed system with the limitation stated.

Go tests cover auth, roles/ownership, CSRF, input limits, credits, retries, crash recovery, pricing, subscription events, and error mapping. Python tests cover aliases/protected team qualifiers, event identity/time, home-away orientation, exact lines, settlement equivalence, confidence/candidate ambiguity, unsupported markets, partial slips, and adapter verification.

Integration tests use both services and a real PostgreSQL test instance. Exercise timeouts, Python-down, malformed/wrong-version responses, duplicate requests, one-credit concurrency, all-destination partial failure, stale previews, unauthorized confirmation, and provider-outcome reconciliation. Maintain golden negative fixtures: senior vs U21, men vs women, different dates, swapped teams, first-half vs full-time, 2.5 vs 3.5 totals, different handicap conventions, and missing settlement information.

Browser checks prove the end-to-end mock workflow, explicit partial confirmation, no automatic semantic substitution, history persistence, admin permissions, theme persistence, mobile usability, and keyboard access.

The delivery report must distinguish **tested real**, **tested mock**, **implemented but untested**, **unavailable**, and **planned**, with the test command or evidence for each claim. Do not call mocked bookmaker or payment integrations live. Do not declare the whole system finished while a required phase remains incomplete.

## Engineering references

These references support implementation practice, not availability of any bookmaker or payment provider:

- [Go database transactions](https://go.dev/doc/database/execute-transactions): transactional writes must commit together or roll back.
- [RapidFuzz scoring documentation](https://rapidfuzz.github.io/RapidFuzz/Usage/fuzz.html): text-similarity scores are inputs to matching, not proof of event/market equivalence.
- [FastAPI deployment concepts](https://fastapi.tiangolo.com/deployment/concepts/): plan process startup, restarts, HTTPS, and resource usage.
- [Stripe webhook documentation](https://docs.stripe.com/webhooks): an example of provider-specific signature verification, duplicate-event handling, and webhook delivery semantics; it is not a recommendation or promise of provider availability.
