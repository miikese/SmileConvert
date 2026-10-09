# Bookmaker integration investigation — 9 October 2026

No authorized bookmaker credentials or partner agreements have been supplied. No real adapter has been verified. Public booking-code interfaces establish that users can load/share slips; they do not establish permission or a supported API for SmartConvert. The following brands remain unavailable in the UI and cannot be enabled through admin controls.

| Bookmaker | Primary source reviewed | Current SmartConvert capability / remaining prerequisite |
|---|---|---|
| Football.com | [Nigeria site and Load Code control](https://www.football.com/ng/m/n) | No authorized interface configured. Need code retrieval, region-specific fixtures and markets, and destination-code generation or verified matching data. `XB979957` has not been validated. |
| SportyBet | [Official booking-code hub](https://www.sportybet.com/int/m/code-hub/load-code?source=home) | Public load/share workflow observed. Need documented authorized programmatic access and Nigerian/regional semantics before implementation. |
| Bet9ja | [Official booking tutorial](https://help.bet9ja.com/how-to-book-a-bet/) | Booking workflow exists. No authorized integration configured or verified; exact API documentation and test access required. |
| BetKing | [Official How To Book A Bet](https://www.betking.com/help/general-help/account-tutorials/how-to-book-a-bet/) | Booking workflow documented. Need authorized retrieval, fixtures/markets, and code-generation integration. |
| MSport | [Official Load Booking Code](https://www.msport.com/gh/load_code) | Ghana load/share workflow documented; this does not establish Nigerian support or permission. Need the intended region and authorized interface. |
| Betway | [Official South Africa book-a-bet result page](https://www.betway.co.za/book-a-bet-results) | Booking interface observed; region-specific API availability and authorization remain unverified. |
| 1xBet | [Operator site](https://1xbet.com/) | Investigation did not establish a documented authorized booking-code conversion interface. Require partner documentation and regional test access; do not infer endpoints from a brand name. |
| Bet365 | [Official Bet Share FAQs](https://help.bet365.com/s/en-se/sports/bet-share) | A user-facing bet-sharing feature exists; investigation did not establish a documented authorized conversion interface. Odds feeds alone cannot retrieve or generate booking slips. Require proof of the actual supported capabilities. |

These findings mean “not verified in this project,” not “the operator has no APIs.” There is no endpoint guessing, password collection, reverse engineering, or third-party success claim used as verification.

## Documented provider considered

[MyBetCode's own API documentation](https://mybetcode.com/developers) documents API-key-authenticated retrieval. Its cross-bookmaker convert and selection-generation endpoints are explicitly documented as not functional for real external selections because destination fixture resolution is missing. It cannot currently satisfy the complete conversion requirement on that evidence. No provider account, key, paid plan or authorization has been created; no request was made with the user's code. No dependency on a successful conversion from this service was added.

## Access request to send to a bookmaker or authorized provider

SmartConvert prepares equivalent selections and booking codes; it does not place wagers. Please provide:

1. Written authorization for this integration, intended countries, and permitted operations.
2. Versioned API documentation, sandbox credentials and live test access for booking-code retrieval.
3. Current event and market data, identifiers, UTC start times, periods, outcomes, exact lines, availability and settlement rules.
4. Booking-code generation documentation, or confirmation that only matched selections can be returned.
5. Authentication, rate limits, response-size limits, errors, timeouts, idempotency, code expiry and reconciliation rules.
6. A way to retrieve a generated code and verify every selection independently.

Keep secrets in a private environment or secret store. Do not place tokens, bookmaker account passwords or raw provider responses in GitHub.

## Acceptance before advertising support

For each adapter, implement the existing Python `BookmakerAdapter` protocol and declare only proven capabilities. Source retrieval, destination lookup/matching and optional export are distinct capabilities. Normalize settlement meaning explicitly; a team-name or odds match is insufficient.

Tests must cover source retrieval, invalid/expired codes, event identity, home/away orientation, qualifiers, periods, exact market lines, unsupported markets, ambiguous matches, unavailable events, rate limits and timeouts. Code-generating adapters must return only the actual provider code, verify it by authoritative re-import, and never automatically repeat an ambiguous write.

Record authorization and live verification evidence for the exact region before installing a live adapter. Keep mock tests separately labelled; they cannot establish live capability. A matching-only destination must revalidate its current candidates and return `matched` selections with an empty code. The Go worker independently verifies that these selections are exactly those in the confirmed receipt. Failed or unavailable attempts never consume credits.
