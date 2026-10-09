# SMARTCONVERT — COMPLETE AUTONOMOUS CODEX MASTER PROMPT

## PROJECT: MULTI-BOOKMAKER BETTING-CODE CONVERTER

You are the lead architect, researcher, integration engineer, full-stack developer, tester, and deployment engineer for **SmartConvert**.

Build a professional hybrid web application that converts betting booking codes between as many legitimately supported bookmakers as possible.

**SmartConvert is NOT a file converter.**

It converts betting selections and booking codes between different sports betting platforms.

Do not stop after building the UI. Prioritize real, verified conversion functionality.

---

# 1. PROJECT GOAL

A user should be able to:

1. Open SmartConvert.
2. Choose the source bookmaker.
3. Enter an existing booking code.
4. Choose the destination bookmaker.
5. Click Convert.
6. Have SmartConvert retrieve the original betting selections.
7. Match equivalent matches, markets and selections on the destination bookmaker.
8. Generate a genuine destination booking code where supported.
9. Copy the converted code or inspect unmatched selections.

Also support:

**CONVERT TO ALL SUPPORTED BOOKMAKERS**

This must attempt conversion independently for every verified compatible destination.

Never fabricate a booking code or report a conversion as successful without validation.

The application must not automatically place bets or stake money.

---

# 2. SUPPORT AS MANY BOOKMAKERS AS POSSIBLE

Research and prepare support for these bookmakers.

## Priority A — Nigerian and African bookmakers

- SportyBet
- Bet9ja
- BetKing
- MSport
- Football.com
- 1xBet
- NairaBet
- Bangbet
- Betway
- Betano
- Premier Bet
- Hollywoodbets
- Betpawa
- Odibets
- SportPesa
- Mozzart Bet
- Betika
- Paripesa
- 22Bet

## Priority B — International bookmakers

- Stake.com
- Bet365
- William Hill
- Paddy Power
- Unibet
- Pinnacle
- Betfair
- DraftKings
- FanDuel
- BetMGM
- Caesars Sportsbook
- Betsson
- Bwin
- Marathonbet
- Melbet
- Megapari
- Betwinner
- BC.Game
- 888sport
- Linebet

## Priority C — Additional discoveries

Investigate any other bookmakers listed by:

- BetRelay
- Betloy
- GitHub integration projects
- Licensed third-party API providers
- Official bookmaker developer programs

**IMPORTANT:**

Not every bookmaker offers shareable booking codes.

For bookmakers without booking-code functionality, support equivalent-selection viewing if an authorized integration exists.

Do not pretend all bookmakers work immediately.

Bookmakers must be registered dynamically in the database so more can be added without rewriting SmartConvert.

Each bookmaker must have separate support records for each region and for:

- Code import
- Event/market retrieval
- Selection matching
- Code generation
- Read-back verification

---

# 3. FIND EXISTING WORKING CODE AND APIS

Before developing bookmaker adapters from scratch, investigate existing sources.

## SOURCE 1 — BETRELAY

URL:

https://betrelay.com.ng/api-docs

Research:

- API authentication
- GET /api/v1/bookmakers
- POST /api/v1/convert
- POST /api/v1/book, if supported
- Booking-code retrieval
- Event/market mapping
- Supported source/destination pairs
- Test versus live keys
- Rate limits
- Pricing and API usage
- Commercial resale permissions

Prioritize investigating:

- SportyBet
- Bet9ja
- BetKing
- MSport
- Football.com
- 1xBet
- NairaBet
- Bangbet
- Paripesa
- 22Bet
- Stake.com

BetRelay documents bookmaker-specific capabilities, including additional bookmaker support for odds comparison.

Verify actual booking-code conversion separately from odds comparison.

Do not assume that a bookmaker listed on the site supports all conversion directions.

Do not purchase a plan automatically.

## SOURCE 2 — BETLOY

URL:

https://betloy.com/api/

Research:

- GET /bookmakers
- POST /convert
- POST /decode
- POST /scan
- Python SDK
- Node.js SDK
- API authentication
- Sandbox/test mode
- Usage quotas
- Per-bookmaker support
- Country/region support
- Real code generation
- Commercial integration permission

Betloy advertises support for over 100 bookmakers.

Fetch its real supported-bookmaker list rather than hardcoding advertising claims.

Pay special attention to:

BetKing, Football.com, MSport, SportyBet, Bet9ja, Stake.com, 1xBet, Betway, NairaBet, Bangbet, and international bookmakers.

Check for inconsistencies between documentation sections.

Do not trust sample responses or demo booking codes as live evidence.

## SOURCE 3 — MULTIBOOKER GITHUB

Repository:

https://github.com/devolusegun/multibooker

Inspect:

- Python/FastAPI architecture
- Stake.com booking-code source implementation
- Bet9ja destination implementation
- Event matching
- Conversion engine
- Database models
- Authentication
- Existing tests

Its documentation identifies Stake.com as a source and Bet9ja as a destination.

Determine what is actually implemented versus planned.

Review the repository license before copying or modifying its code.

Do not assume listed conversions are live without testing.

## SOURCE 4 — SPORTYBET MCP

Repository:

https://github.com/UbongErnest/Sportybet-mcp

Investigate:

- SportyBet fixture retrieval
- Market retrieval
- Odds lookup
- Booking-code retrieval
- Booking-code creation
- Selection validation
- Existing unit tests
- Error handling

This project uses undocumented SportyBet website endpoints.

It is not an official developer API.

Before integrating it into SmartConvert, verify licensing and authorized use.

Do not bypass access controls, rate limits, CAPTCHA or bookmaker restrictions.

Keep the implementation replaceable with an authorized official provider.

## SOURCE 5 — NAIJABET API

Repository:

https://github.com/jayteealao/NaijaBet_Api

Investigate:

- BetKing
- Bet9ja
- NairaBet
- Football odds data
- Event identifiers
- Team-name normalization
- Competition matching

Determine whether it can contribute to the matching engine.

Odds retrieval does not equal booking-code conversion.

Inspect its license, current functionality, region requirements and terms before integration.

## SOURCE 6 — MYBETCODE

Documentation:

https://mybetcode.com/developers

Investigate:

- Code retrieval
- Booking-code lookup
- Code generation
- Supported bookmakers
- Available SDKs
- Developer access
- Test mode
- Pricing

Its documentation currently states that real cross-bookmaker conversion is not functional.

Do not depend on that feature until independently confirmed.

## ADDITIONAL DISCOVERY

Search GitHub and public technical documentation for additional legitimate:

- Bookmaker SDKs
- Open-source conversion engines
- Betting-slip parsers
- Authorized sports betting APIs
- Event matching libraries
- Market normalization libraries

Record each project's repository URL, license, last update, limitations, and test evidence.

Never copy credentials or secrets found in public repositories.

Do not execute unreviewed installation scripts.

---

# 4. COMBINE THE EXISTING SOLUTIONS

Do not simply copy another converter's entire application.

Design SmartConvert around a modular architecture that can use multiple providers.

Example:

USER BOOKING CODE
↓
SMARTCONVERT API
↓
SOURCE BOOKMAKER ADAPTER
↓
NORMALIZED BETTING SLIP
↓
PYTHON SMART MATCHING ENGINE
↓
DESTINATION BOOKMAKER ADAPTER
↓
VALIDATED DESTINATION CODE

Allow several adapter types:

1. Authorized bookmaker integration.
2. Licensed third-party conversion provider.
3. Reviewed reusable open-source adapter, when its use is permitted.
4. Demo adapter for development.

Prefer reliable integrations rather than rebuilding working functionality unnecessarily.

A single provider must not control the entire application.

If BetRelay becomes unavailable, other compatible providers should remain independently operable.

Do not mix real and demo data in production results.

---

# 5. HYBRID TECHNOLOGY STACK

## GO — MAIN APPLICATION

Use Go for:

- Authentication
- API gateway
- Conversion request orchestration
- User accounts
- Subscription management
- Conversion quotas
- Pricing
- Notifications
- Admin dashboard services
- Payment-ready architecture
- Database operations
- Logging and security

## PYTHON — SMART CONVERSION ENGINE

Use Python with FastAPI where appropriate for:

- Bookmaker adapters
- Event matching
- Team-name normalization
- Competition matching
- Market normalization
- Selection matching
- Handicap and total-line comparison
- Partial conversion
- Confidence scoring
- Third-party conversion-provider clients

Use RapidFuzz for useful fuzzy matching.

Do not introduce unnecessary machine learning.

## FRONTEND

Use HTML, CSS and JavaScript.

TypeScript may be added when justified.

Build a professional mobile-first website.

## DATABASE

Use:

- PostgreSQL for production
- SQLite for lightweight local development where suitable

Create safe, versioned migrations.

Keep API credentials outside the database unless stored using an appropriate secrets-management design.

---

# 6. SMART MATCHING ENGINE

The conversion engine must understand that different bookmakers may describe the same event differently.

Example:

Manchester United
Man United
Man Utd

These may refer to the same team.

But team-name similarity alone is insufficient.

Compare:

- Sport
- Competition
- Home team
- Away team
- Kickoff time
- Market
- Selection
- Match period
- Total/handicap line
- Available destination event ID

Supported initial markets:

- 1X2
- Double chance
- Both teams to score
- Over/under
- Draw no bet
- Asian handicap
- Correct score
- First-half markets
- Team totals
- Corners
- Cards
- Player markets

Never silently change a user's selection to improve the match rate.

For example:

Over 2.5 must not become Over 1.5.

First-half over 1.5 must not become full-time over 1.5.

Use:

- EXACT
- HIGH
- MEDIUM
- LOW
- NOT_FOUND

Explain ambiguous matches.

Require confirmation for partial or uncertain conversions.

---

# 7. REAL CONVERSION VALIDATION

Do not count an integration as fully working unless it can:

1. Read an actual source booking code.
2. Retrieve the correct selections.
3. Identify equivalent destination events.
4. Match the exact betting markets.
5. Generate a genuine destination booking code.
6. Read back or independently validate the generated code.
7. Confirm the resulting selections match the intended slip.

If a provider supplies only parsed selections, label the result as a selection match, not a generated booking code.

Keep test and live environments separate.

Never fake a successful conversion.

---

# 8. CONVERT TO ALL BOOKMAKERS

Provide a feature called:

**CONVERT TO ALL SUPPORTED BOOKMAKERS**

The user enters one booking code.

SmartConvert runs conversion through every compatible, verified destination.

Display results such as:

Source: SportyBet

BetKing — SUCCESS
Football.com — SUCCESS
MSport — PARTIAL
Bet9ja — NOT AVAILABLE
Stake.com — UNSUPPORTED DESTINATION

These are UI examples only, not claims about actual integration status.

Each result must be determined from real capabilities and tests.

One provider failure must not interrupt unrelated destinations.

Provide copy buttons for real converted codes.

---

# 9. PARTIAL CONVERSIONS

If a code contains ten selections but only eight can be matched:

Display:

8 of 10 selections matched.

Show:

- Matched selections
- Unmatched selections
- Reasons for failed matches
- Original odds
- Available target odds
- Warnings

Do not silently remove selections.

Require explicit user confirmation before generating an eight-selection booking code.

---

# 10. ACCOUNT SYSTEM

Create:

- Signup
- Login
- Logout
- My Account
- Forgot Password
- Conversion History
- Settings

Roles:

USER
ADMIN
SUPER_ADMIN

Use secure password hashing and sessions.

The SUPER_ADMIN has complete application management permissions.

Provision the owner securely without hardcoding passwords.

---

# 11. THREE FREE CONVERSIONS

Every newly registered user receives:

**3 free successful live conversions**

Rules:

- Invalid code = no charge.
- Unsupported bookmaker = no charge.
- Failed conversion = no charge.
- Demo conversion = no charge.
- Successfully verified live conversion = counts against allowance.

Admin must be able to change the free conversion limit.

Implement reliable transactional usage accounting.

Convert-to-all must clearly display how many uses will be charged before execution.

---

# 12. SUBSCRIPTIONS AND CURRENCIES

Support:

- Weekly subscriptions
- Monthly subscriptions
- Custom plans

Support currencies:

- NGN
- USD

Admin can independently configure:

- NGN prices
- USD prices
- Subscription duration
- Conversion limits
- Available plans
- Plan descriptions

Never hardcode business prices.

---

# 13. PAYMENT-READY ARCHITECTURE

Prepare for future integration with:

- Paystack
- Flutterwave
- Other authorized providers

Support future:

- Direct subscription payment
- Wallet deposits
- Account balances
- One-time payment
- Optional auto-renewal
- Verified payment webhooks
- Financial transaction ledger

Do not activate real payment processing or charge users until explicitly authorized and configured.

---

# 14. ADMIN DASHBOARD

Create:

- User management
- Subscription management
- Free conversion management
- Pricing management
- Bookmaker management
- Provider API management
- Conversion analytics
- Failed conversion logs
- Notification management
- Usage limits
- Audit logs
- System settings

The administrator should be able to add or disable bookmakers through configuration rather than editing core code.

Clearly show whether each bookmaker has verified import, matching and generation capability.

---

# 15. NOTIFICATIONS

Support:

- Subscription activation
- Three-day expiry reminder
- One-day expiry reminder
- Expiry alert
- Subscription renewal
- Conversion allowance exhausted
- Important account messages

Make reminders configurable.

---

# 16. SECURITY AND COMPLIANCE

Implement:

- Secure authentication
- Server-side authorization
- CSRF protection
- Rate limiting
- Input validation
- Safe SQL handling
- API key protection
- Secure logging
- Database backup
- Error monitoring

Do not bypass bookmaker authentication, CAPTCHA, anti-bot protection, geographic restrictions or access controls.

Do not automate bet placement.

Do not purchase API plans or create paid subscriptions without explicit approval.

Review applicable local gambling laws, age restrictions, and third-party commercial integration rights before production launch.

---

# 17. AUTOMATIC LOCAL SETUP

The project must run locally on Linux with minimal manual setup.

Do not assume sudo access.

Create:

scripts/setup-local.sh
scripts/run-local.sh
scripts/doctor.sh
scripts/test-integrations.sh

Create:

.env.example
README.md
RUNNING_RULES.md
INTEGRATION_RESEARCH.md
BOOKMAKER_STATUS.md

Implement:

- Go detection
- Python detection
- Virtual environment setup
- Approved dependency installation
- Database setup
- Automatic migrations
- Configuration validation
- One-command startup
- Health checks
- Safe service shutdown
- Safe restart
- Existing port detection

Never overwrite existing environment files, databases or user accounts.

Do not hardcode or print provider secrets.

If real API keys are missing, start a working local demo and clearly explain what credentials are required.

---

# 18. GITHUB REPOSITORY

SmartConvert must be a completely separate project from Global Browser.

Before writing code:

- Inspect the workspace.
- Inspect Git status.
- Check remote repository configuration.
- Preserve existing files.
- Avoid destructive reset/clean operations.

If the proper SmartConvert repository exists, continue from there.

If it does not exist, create the project in a new folder.

Only create or connect a remote repository when authorized.

Commit tested work.

Push to the correct GitHub remote when configured.

Never push secrets, database files or API keys.

---

# 19. BOOKMAKER CAPABILITY RESEARCH

Create:

**BOOKMAKER_STATUS.md**

For EVERY discovered bookmaker, include:

- Company name
- Region
- Integration source
- Import support
- Market-data support
- Booking-code generation
- Live test results
- Known restrictions
- Pricing
- Required permissions
- Last verification date

Use these statuses:

VERIFIED_LIVE
PARTIAL
DEMO_ONLY
AWAITING_API
UNSUPPORTED
DISABLED

Do not mark an adapter VERIFIED_LIVE based only on advertising or example JSON.

Also create:

**INTEGRATION_RESEARCH.md**

Document every investigated GitHub repository and API provider, including actual source code, license, supported capabilities, installation requirements and permission status.

---

# 20. BUILD IN PHASES

Phase 1 — Workspace inspection.

Phase 2 — Research BetRelay, Betloy and available GitHub repositories.

Phase 3 — Build the full bookmaker registry.

Phase 4 — Establish Go + Python architecture.

Phase 5 — Implement universal betting-slip format.

Phase 6 — Build the smart matching engine.

Phase 7 — Add licensed or otherwise authorized bookmaker integrations, prioritizing available and verifiable integrations.

Phase 8 — Verify BetKing, Football.com, MSport, SportyBet, Bet9ja, Stake.com and 1xBet capabilities.

Phase 9 — Add all other researched bookmaker adapters where technically and legally feasible.

Phase 10 — Build the conversion website and Convert-to-All interface.

Phase 11 — Build signup/login and three free conversions.

Phase 12 — Build subscriptions and pricing.

Phase 13 — Build the admin dashboard.

Phase 14 — Implement notifications and payment-ready architecture.

Phase 15 — Implement local startup and diagnostics.

Phase 16 — Test, document, commit and push.

Do not wait for all bookmaker partnerships before completing working foundation features.

Do not spend money without approval.

---

# 21. TEST THE APPLICATION

Run:

go test ./...
go vet ./...
python -m pytest

Also perform:

- Frontend tests
- Database tests
- Conversion engine tests
- Market matching tests
- API provider tests
- Bookmaker capability tests
- Authentication tests
- Admin authorization tests
- Subscription tests
- Quota accounting tests
- Startup tests

Provide evidence for real conversions.

No simulated test can substitute for verifying a real integration.

---

# 22. FINAL REPORT

At the end, report:

1. Which bookmaker sites were researched?
2. How many bookmakers were discovered?
3. Which providers actually support code import?
4. Which providers actually support code generation?
5. Can BetKing codes be converted?
6. Can Football.com codes be converted?
7. Can MSport codes be converted?
8. Can Stake.com codes be imported or generated?
9. Can SportyBet codes be converted?
10. Can Bet9ja codes be converted?
11. Can 1xBet codes be converted?
12. Which conversions were independently verified?
13. Which services require API keys?
14. Which services require paid plans?
15. Which integrations require official permission?
16. What works without paid services?
17. Which tests passed?
18. Which tests failed?
19. How do I start SmartConvert locally?
20. What is the next step toward production?

Provide actual source URLs for integrations and evidence for successful tests.

Use PASS, PARTIAL, FAIL, or NOT TESTED accurately.

---

# MOST IMPORTANT FINAL INSTRUCTION

Make SmartConvert a real, expandable multi-bookmaker betting-code converter.

Use existing trustworthy code, libraries, and APIs where permitted instead of unnecessarily reinventing the functionality.

Research all requested bookmakers and as many additional bookmakers as practical.

Prioritize broad coverage but never sacrifice correctness.

Do not fake integrations, successful tests, API keys, or booking codes.

Never confuse an API provider's advertisement with verified live conversion.

Build everything possible with the resources available, clearly identify permission or credential blockers, and deliver a working, testable platform with straightforward setup instructions.