# SmartConvert integration research — 9 October 2026

## Follow-up checked on 16 October 2026

The documented [BetRelay](https://betrelay.com.ng/api-docs) and
[MyBetCode](https://mybetcode.com/developers) public catalogue endpoints returned
34 and 49 regional entries respectively in the current read-only check. These
are reachable catalogue snapshots. Keyed operations and live conversion remain
unverified without account-issued credentials.

[Betloy's API reference](https://betloy.com/api) documents `success: true` and a
human-readable success message. The client now accepts that envelope and rejects
explicit negative responses. A probe of its documented unauthenticated
`/api/v1/health` returned HTTP 404; connection diagnostics use its catalogue and
usage operations, with a provider key, instead of assuming that health route works.

Official alternatives also require appropriate account access:
[Betfair](https://developer.betfair.com/) documents an Exchange API;
[Pinnacle](https://www.pinnacle.com/en/api) describes its access application;
[Entain's Sports API](https://sportsapi.sportingbet.com/) requires registration and
approval. None of these reviewed sources establishes the booking-code pipeline
required by the current SmartConvert adapters. No unlisted endpoints were added.

[The setup guide](docs/PROVIDER_SETUP.md) records how to configure keys, inspect
sanitized reports and continue independent live acceptance. Automated fixtures
test protocol handling; they are not real bookmaker conversion evidence.

**PARTIAL:** API clients and the expandable integration framework are implemented. **NOT TESTED:** authenticated live bookmaker conversions. No provider keys or commercial permissions were supplied. No accounts, paid plans or purchases were created, and no bookmaker controls were bypassed.

## APIs investigated

| Source | Actual evidence and implementation decision |
|---|---|
| [BetRelay documentation](https://betrelay.com.ng/api-docs) and [public catalogue](https://betrelay.com.ng/api/v1/bookmakers) | Public catalogue GET passed with 17 entries; individual `input_disabled`/`output_disabled` flags and countries differ. The client implements catalogue, usage, `/convert` and Pro/Enterprise `/book`. `X-API-Key` uses test/live key prefixes. Catalogue listings are claims, not completed conversions. The documented booking endpoint may omit selections; strict preview confirmation and authoritative read-back must precede any runtime adapter approval. Free keys are test-only; live and booking access depend on account/plan. Domain restrictions and commercial permissions must be confirmed. [Terms](https://betrelay.com.ng/terms) were reviewed; no SmartConvert resale agreement was established. |
| [Betloy documentation](https://betloy.com/api/) | Catalogue GET returned 401 without a key. The client implements Bearer authentication, catalogue, decode, usage and the documented numeric `from_bookie_id`/`to_bookie_id` conversion request. Sandbox uses `test=true`. The page's request-limit table and FAQ disagree; account-level limits need confirmation. SDK names are advertised but were not installed or trusted without package/API review. Its public brand directory informed research candidates, not support flags. No actual authenticated supported-pair list or generated code was obtained. |
| [MyBetCode documentation](https://mybetcode.com/developers) and [public catalogue](https://api.mybetcode.com/api/v1/bookmakers) | Public catalogue GET passed with 29 entries. Catalogue, source retrieval and usage clients are implemented. Keyed calls require `X-API-Key`; live-key access depends on plan. The documentation says cross-bookmaker conversion and hand-built generation lack fixture resolution. Those operations are deliberately unavailable through this client. Listed regions do not prove import support, and no live code was retrieved. |
| [The Odds API bookmaker coverage](https://the-odds-api.com/sports-odds-data/bookmaker-apis.html) | Reviewed as a possible licensed market-data source for international brands. Odds/event data cannot establish booking-code import, generation or commercial bookmaker permissions. No key or feed adapter installed. |
| [Betfair developer licensing](https://developer.betfair.com/vendor-program/faq/) | Reviewed the vendor program. Its exchange APIs are a different product from Sportsbook booking-code conversion ([official Sportsbook API limitation](https://support.developer.betfair.com/hc/en-us/articles/115003886731-Can-I-place-Sportsbook-bets-via-the-API)); no bookmaker-code adapter or license was obtained. |
| [Pinnacle official API programme](https://www.pinnacle.com/en/api) | Reviewed as an official API access route. No approved access, regional deployment permission or share-code interface was established. |

Provider pricing and quota details can change and depend on the user's account. The app sets its own business prices independently in NGN/USD and never purchases provider plans. Provider failures are sanitized, generation writes are not retried automatically, and a provider's successful JSON is never treated as independent live verification.

## Repositories investigated

| Repository / primary source | License / last push | Actual source inspected and findings |
|---|---|---|
| [devolusegun/multibooker](https://github.com/devolusegun/multibooker) | No license detected in repository metadata; last push 2026-04-11 | Inspected `app/routes/convert.py`, `app/services/matcher.py`, `app/services/generators/bet9ja_gen.py` and `app/services/fetchers/bet9ja.py`. The Bet9ja generator simulates a code and the fetcher returns placeholder odds. README support claims do not establish a working conversion. FastAPI/PostgreSQL architecture was considered; no code copied or installation scripts executed. |
| [UbongErnest/Sportybet-mcp](https://github.com/UbongErnest/Sportybet-mcp) | No license detected in repository metadata; last push 2026-08-21 | Inspected `src/client.ts`, `src/validation.ts`, `test/booking.test.ts` and `package.json`. It contains fixture/market access and non-staking share-code operations using undocumented website endpoints. Maintainer verification claims are not SmartConvert verification. Node 24+ setup was not installed. Both reuse licensing and bookmaker authorization remain unresolved; no code copied. |
| [jayteealao/NaijaBet_Api](https://github.com/jayteealao/NaijaBet_Api) | MIT; last push 2026-09-21 | Inspected BetKing, Bet9ja and NairaBet implementations, `TESTING_PROOF.md` and LICENSE. It retrieves/normalizes odds and includes tests for blocking and live rows. This does not supply verified booking-code conversion. MIT permits code reuse subject to its notice; bookmaker endpoint/commercial rights are separate. No scraper or browser-automation adapter was installed. |

Required packages for SmartConvert itself remain the reviewed, pinned Go/Python dependencies. RapidFuzz is used for explainable matching, not predictions. No external project credentials, tokens or source installation scripts were imported.

## Current implementation and acceptance

The database registry contains all 39 requested Priority A/B brands and additional research discoveries. Country/provider support records store advertised import, market, matching, generation and read-back separately. Runtime capabilities come from installed, authenticated adapters; admin registration cannot create a functioning integration.

[Authorized adapter instructions](docs/AUTHORIZED_ADAPTERS.md) describe the reviewed normalized gateway protocol and the explicit live verifier. Signed acceptance evidence is bound to the configured adapter and region, records only actually checked capabilities and expires after seven days. Source-only evidence cannot enable generation. Every generated live code still undergoes read-back verification on every conversion.

No researched bookmaker has an independently verified live conversion in this delivery. Four fictitious fixtures exercise import, matching, partial slips, code read-back and matching-only output locally.

Production legal review remains open: deployment countries, operator entity and the service's licensing category have not been established. The age confirmation, region controls and no-staking design do not certify legal availability. Resolve the actual deployment jurisdiction with the relevant regulator and obtain written third-party commercial permission before launch.
