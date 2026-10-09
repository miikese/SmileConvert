SMARTCONVERT — HYBRID GO + PYTHON ARCHITECTURE (UPDATE TO MASTER PROMPT)

Update the existing SmartConvert master development prompt. Do not limit the
project to Go alone. Preserve ALL other original requirements (accounts, admin
dashboard, free conversions, subscriptions, notifications, NGN/USD pricing,
future payments). Build incrementally and prove each phase before the next.

────────────────────────────────────────
1. ARCHITECTURE OVERVIEW
────────────────────────────────────────
Browser (HTML/CSS/JS) → Go core backend (public) → Python matching engine
(private, internal only) → bookmaker adapters.

Go is the only public entry point and the only writer to the database.
Python is stateless: it receives a normalized request, returns a result, and
never touches the database directly.

────────────────────────────────────────
2. GO — CORE BACKEND
────────────────────────────────────────
- Registration, login, sessions/JWT, password hashing (argon2id or bcrypt)
- Roles: USER, ADMIN, SUPER_ADMIN with enforced authorization on every route
- Subscription management and admin-controlled pricing (NGN and USD)
- Free tier: 3 free SUCCESSFUL conversions per user
    * Define "successful": full conversion, or partial conversion the user
      explicitly confirmed. Failed, cancelled or unconfirmed-ambiguous
      conversions do not consume a free credit.
    * Decrement credits atomically (transaction) to prevent race abuse.
- Notifications (in-app first; email-ready interface)
- Payment-ready architecture: provider interface + stubbed provider, webhook
  endpoint skeleton with signature verification, no real keys required
- API gateway, conversion orchestration, conversion history
- Rate limiting (per IP and per user), input validation, CORS, security headers
- Audit log for admin actions (price changes, role changes)

────────────────────────────────────────
3. PYTHON — SMART CONVERSION ENGINE (FastAPI)
────────────────────────────────────────
- Booking-code import adapters (one module per bookmaker)
- Universal bet-slip normalization into one internal schema
- Team and competition matching: normalization (case, accents, abbreviations,
  "FC/SC/U21" etc.), RapidFuzz scoring, alias tables
- Event start-time matching with tolerance window
- Market-equivalence detection (1X2, Double Chance, DNB, Over/Under, BTTS,
  Asian handicap, etc.)
- Handicap and total-line comparison (a different line is a DIFFERENT market)
- Match confidence scoring (0–100) with a per-selection explanation
- Partial conversion analysis (which selections converted, which failed, why)
- Alternative equivalent markets, clearly labelled as alternatives
- Optional future ML-assisted matching (design the hook only; no ML required)

Safety rules (non-negotiable):
- Never silently change the meaning of a selection.
- Same market, same line, same outcome side are required for auto-accept.
- Thresholds (configurable): high confidence = auto-accept; medium = require
  user review; low = reject and report. Any mismatch in market type, line or
  outcome is a hard fail regardless of name-match score.
- Every result includes: confidence, matched fields, mismatched fields,
  and a human-readable "why this matched" explanation.

────────────────────────────────────────
4. FRONTEND — JAVASCRIPT + HTML/CSS
────────────────────────────────────────
- Responsive homepage and booking-code conversion interface
- Source bookmaker and destination selection, plus "Convert to all"
- Signup/login, user dashboard (credits, plan, history)
- Admin dashboard (users, pricing, adapter health, notifications)
- NGN/USD pricing display and currency toggle
- Notifications center
- Dark/light mode (persisted)
- Review screen for ambiguous conversions: show original vs proposed
  selection side by side with confidence and explanation; user must confirm.
- Mobile-first; keep dependencies minimal (vanilla JS acceptable).

────────────────────────────────────────
5. DATABASE
────────────────────────────────────────
- PostgreSQL in production; SQLite allowed for lightweight local development.
- One authoritative schema with versioned migrations.
- Go owns all writes. Python has no DB credentials.
- Core tables: users, roles, subscriptions, plans, prices, credits_ledger,
  conversions, conversion_items, notifications, adapter_health, audit_log.

────────────────────────────────────────
6. GO ↔ PYTHON COMMUNICATION
────────────────────────────────────────
- Versioned internal API (/internal/v1/...) with defined request/response
  schemas (OpenAPI/JSON Schema) shared by both sides.
- Python bound to localhost/private network only; never publicly exposed.
- Service-to-service auth (shared secret or HMAC header) where applicable.
- Timeouts, bounded concurrency, limited retries (idempotent calls only),
  circuit-breaker-style fallback, and clear error codes.
- Request ID propagated end-to-end and included in logs.

────────────────────────────────────────
7. UNIQUE SMARTCONVERT FEATURES
────────────────────────────────────────
Smart event matching; market normalization; confidence scores; match
explanations; partial conversion; convert to all supported bookmakers;
alternative equivalent markets; conversion history; adapter health
monitoring; user confirmation for ambiguous conversions.

────────────────────────────────────────
8. BOOKMAKER INTEGRATIONS
────────────────────────────────────────
- Start with a mock bookmaker adapter set (2–3 fake bookmakers with realistic
  differences in team names and market naming) to prove the full pipeline.
- Every adapter implements one interface: parse_code(), normalize(),
  generate_code(), health_check().
- Each adapter has a status: mock | live | unavailable | disabled, shown in the
  UI and admin dashboard.
- Real integrations only through documented, authorized interfaces or
  official partner access. No scraping that violates terms of service, no
  reverse-engineered private endpoints.
- Never invent booking codes, endpoints or successful conversions. If an
  integration can't be verified, mark it unavailable.

────────────────────────────────────────
9. SETUP, HOSTING AND DOCS
────────────────────────────────────────
- Keep both services lightweight; no unnecessary microservices.
- One command to start everything (Makefile or run script), plus a
  development setup script that installs Go modules and Python dependencies.
- .env.example with every setting documented; no secrets committed.
- Deployment config to run both services together (docker-compose or a
  single-host process manager setup), with health-check endpoints.
- README.md: overview, architecture diagram, install steps for Go AND Python,
  how to run, how to test.
- RUNNING_RULES.md: operating rules, environment variables, ports, what is
  mock vs live, troubleshooting.
- The basic mock conversion engine must not require paid APIs.

────────────────────────────────────────
10. COMPLIANCE AND SAFETY
────────────────────────────────────────
- Display responsible-gambling and age (18+) notices.
- Allow admins to restrict bookmaker availability by region.
- Do not store bookmaker credentials; the app converts slips, it does not
  place bets.
- Log conversions for history, but avoid storing unnecessary personal data.

────────────────────────────────────────
11. TESTING
────────────────────────────────────────
- Go tests: auth, role authorization, free-credit logic (including race
  conditions), rate limiting, validation, error handling.
- Python tests (pytest): normalization, name matching, market equivalence,
  line comparison, confidence thresholds, partial conversion.
- Integration tests: Go → Python over the internal API, including timeout,
  Python-down and invalid-response cases.
- Golden-file test set of tricky matches (similar team names, different
  lines, same teams but different dates) to prevent false positives.
- Do not claim a feature works without a passing test. Final report must
  list each feature as: tested / untested / mocked.

────────────────────────────────────────
12. DELIVERY PHASES (STOP AND VERIFY BETWEEN EACH)
────────────────────────────────────────
Phase 1: Repo structure, schema, config, one-command startup.
Phase 2: Go auth, roles, credits, pricing — tested.
Phase 3: Python engine with mock bookmakers + Go↔Python integration — tested.
Phase 4: Frontend conversion flow, review screen, history.
Phase 5: Admin dashboard, notifications, adapter health.
Phase 6: Payment-ready layer, deployment config, docs.
Phase 7: Real integrations, one at a time, only if an authorized interface
         exists.
At the end of each phase: report what was built, what was tested, what is
mocked, and what remains.