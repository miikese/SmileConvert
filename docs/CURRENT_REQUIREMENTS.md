# Current requirements audit — 9 October 2026

The active project is `/home/student/Documents/smartconvert`. It was discovered outside the initial global-browser workspace. Existing source, accounts, runtime configuration and uncommitted owner-transfer work were preserved. The intended GitHub repository is private `miikese/SmileConvert`.

| Requirement | Implementation |
|---|---|
| Go accounts, signup/login, API and admin dashboard | Existing working code, retained and regression-tested. Public signup grants USER role; administrator privileges are checked server-side. |
| Python adapters, event matching, market normalization | Existing FastAPI engine, exact settlement locks and mock adapters retained. Added matching-only adapter capability and explicit unavailable brand catalogue. |
| HTML/CSS/JavaScript frontend | Convert calls the real Go/Python pipeline. Real mode is the default; test mode requires explicit selection. Unverified brands are disabled. |
| PostgreSQL in production | Existing migration/store and production configuration retained. SQLite remains an isolated local-development option. |
| Three free successful conversions | Existing atomic real-credit reservations and settlement retained. Mock results, unsupported attempts and failures do not consume the real allowance. |
| SUPER_ADMIN | Existing owner bootstrap and protected role administration retained. Existing unfinished owner-transfer edits are separate from this change. |
| NGN/USD prices, weekly/monthly plans | Existing versioned independent minor-unit prices and admin-managed plans retained. |
| Conversion history | Existing durable receipts/results retained; code and selections-only outputs are both persisted. |
| Expiry reminders and in-app notifications | Existing periodic subscription-expiry processing and account-private notifications retained. |
| Payment-ready architecture | Existing disabled payment-provider seam and signed test-only events retained. Real payments remain unavailable. |
| Bookmaker support | Four fictitious test adapters. Eight named real brands are investigated and explicitly unavailable. No verified authorized live integration exists. |
| Matched-selections fallback | Implemented end to end. A destination without code generation returns the exact confirmed selections and no invented code. |
| No invented success | Unsupported code `XB979957` is rejected with `ADAPTER_UNAVAILABLE`; engine output destinations, source rows, mock/live classification and matching-only result rows are checked by Go. |
| README and running rules | Existing files updated with actual capabilities, testing, access prerequisites and operating limits. |
| Commit/push | A focused local commit contains the validated change. Push requires working local GitHub write authentication; connector read access is insufficient for a shell push. |

## Verification

`make test` builds the current Go binary, runs Go race tests and Python tests, then starts actual authenticated Go/FastAPI services against an isolated database. The integration covers three destinations together, including matched-selections output, partial exclusion, re-imported mock codes, credit preservation, saved results across restart, ownership, roles, prices, notifications, admin refusal to enable unavailable brands and engine outage behavior.

`make browser-test` tests the Convert button, explicit test-mode selection, matching-only results with no code, reviews, history, notifications, admin controls, currencies and mobile layout using installed Chrome. PostgreSQL concurrency and full pipeline checks use new isolated test databases; no production accounts are touched.

No test success is evidence that Football.com or another real bookmaker is integrated. The external access blocker and acceptance requirements are recorded in [BOOKMAKER_INTEGRATIONS.md](BOOKMAKER_INTEGRATIONS.md).
