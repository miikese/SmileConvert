# SmartConvert delivery evidence — 9 October 2026

This delivery implements both supplied architecture prompts as a local hybrid MVP. **Bookmaker integrations and payments are mocked or unavailable, not live.** The app runs at http://localhost:8090 with Go on loopback 8090 and authenticated private Python on loopback 8091. The portfolio includes a private-source project summary without advertising a public deployment.

| Feature | Status | Evidence |
|---|---|---|
| Go accounts, auth, ownership, CSRF, roles | Tested real application behavior | `go test -race ./...`; full API integration |
| Three-credit reservation and exactly-once settlement | Tested real database behavior | Concurrent tests on SQLite and PostgreSQL 16.15; duplicate settlement/failure/restart tests |
| Private Go→Python versioned API | Tested real application communication | Real FastAPI integration; private endpoint rejects missing service auth; Go malformed/version/down/timeout tests |
| Canonical normalization and meaning locks | Tested matching behavior | 24 Python tests; Go independently rejects semantic mismatches even if engine score is high |
| Demo bookmaker import/preview/export | Tested mock | Four fictitious adapters; generated DEMO codes re-import to the selected rows; Demo View returns matched selections without a code |
| Explicit review and partial receipt | Tested mock workflow | API and browser checks reject unreviewed ambiguity and forbidden totals-line changes |
| Durable jobs and saved history | Tested real local persistence with mocked exports | SQLite/PostgreSQL full workflow; Go restart retains receipts/results; safe deterministic mock recovery |
| User settings, searchable history and notifications | Tested real local application behavior | API integration and Chrome browser checks |
| Admin/super-admin UI, published NGN/USD prices | Tested real local application behavior | Role tests, quote-version preservation and browser draft/publish/currency checks |
| Manual subscriptions | Tested administrative behavior | API integration; explicitly recorded as manual grant, not payment verification |
| Signed local payment events | Tested mock | Custom test provider signature, stale/duplicate/refund/quote checks; production/default disabled |
| Password recovery interface/private development mailbox | Tested development-only behavior | Go reset-token single-use and session revocation test; real email not sent |
| Desktop/mobile/theme/keyboard controls | Tested in installed Chrome | `make browser-test`; `docs/preview.png`, `docs/mobile-preview.png` |
| SQLite backup and restored content | Tested local operation | `scripts/backup.py` snapshot, integrity check, copy restore and row equality |
| PostgreSQL full mock-backed app workflow | Tested on isolated PostgreSQL 16.15 | `SMARTCONVERT_INTEGRATION_DATABASE=... .venv/bin/python scripts/integration.py` |
| Production Compose/systemd examples | Implemented but untested on a production host | Dockerfiles/Compose/config present; this host lacks the Compose plugin; container builds, HTTPS, load and production restore not certified |
| Real bookmaker interfaces | Unavailable | No documented authorized partner/import/export access supplied; no real endpoint or code invented |
| Real payment processing / actual email delivery | Unavailable | No production provider implementation/credentials; checkout disabled |
| Future ML and provider-specific reconciliation | Planned interfaces only | Optional protocol seam; no ML dependency or unauthorized live retry |

Verification commands used:

```sh
make test
make browser-test
SMARTCONVERT_TEST_DATABASE='postgres://student@127.0.0.1:55432/smartconvert_test?sslmode=disable' make test-postgres
SMARTCONVERT_INTEGRATION_DATABASE='postgres://student@127.0.0.1:55432/smartconvert_integration_verified?sslmode=disable' .venv/bin/python scripts/integration.py
# Portfolio:
cd /home/student/portfolio-site && go test ./...
```

The PostgreSQL test server was unpacked and run as the normal user in an isolated temporary directory; it did not require root, alter the system database, or use production data. All test secrets/accounts are isolated and no credentials, runtime database, virtualenv or logs are tracked. Local demo credits never change the real three-credit balance. Production deployment, licensing/availability in any jurisdiction, bookmaker acceptance of real codes and real money processing are not certified by these local checks.

## Current requirements follow-up — 9 October 2026

Continued the existing application without replacing its source or accounts. The workspace defaults to real-bookmaker mode; the named investigation catalogue explicitly reports unavailable integrations. Test mode is an explicit choice. Convert uses the existing authenticated Go/Python pipeline. Added a complete matched-selections result path with exact server-side output validation, and refused unavailable brand activation through admin controls.

Verified this change with Go race tests, 24 Python tests, the real Go/FastAPI integration, installed-Chrome browser checks, PostgreSQL credit concurrency and a full PostgreSQL-backed conversion run. PostgreSQL test databases were newly created at port 55432: `smartconvert_requirements_test` and `smartconvert_requirements_integration`. Test targets now build the current binary before integration checks. Updated browser screenshots show the investigated brand catalogue. No production database or running development account was changed.

Authorized bookmaker access remains unavailable. `XB979957` has not been retrieved or converted; an unsupported attempt fails without consuming a credit. The provider/brand investigation and authorization checklist are in `docs/BOOKMAKER_INTEGRATIONS.md`. Source changes are committed separately from the pre-existing local owner-transfer edits. The GitHub connector can read `miikese/SmileConvert`; this shell currently has no GitHub write authentication, so a push cannot be completed until Git is authenticated.
