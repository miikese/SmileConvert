# Authorized integrations

[Provider setup and connection checks](PROVIDER_SETUP.md) covers private key
configuration, domain restrictions and read-only diagnostics. A saved successful
connection report never substitutes for the live acceptance evidence below.

The bundled BetRelay, Betloy and MyBetCode clients implement documented catalogue and API operations. Their responses remain **unverified provider data**, not working bookmaker adapters. The currently documented payloads do not establish all destination event identifiers, settlement rules, partial-confirmation and authoritative read-back needed by SmartConvert. No live bookmaker adapter is enabled by these clients alone.

Provider discovery is available to SUPER_ADMIN after enabling a provider in the dashboard. The Python engine reads `BETRELAY_API_KEY`, `BETLOY_API_KEY` or `MYBETCODE_API_KEY` privately. Keys never go to browser JavaScript, logs or database tables. Provider environments and permissions are separate settings. Catalogue discovery records advertised capabilities by country without changing runtime capability or live verification status. Calls to book/convert require the corresponding `*_AUTHORIZED=true` flag; this records the operator's already-obtained permission and does not grant permission itself. No purchases or API accounts are created automatically. Write timeouts are never automatically retried.

## Reviewed normalized gateway contract

An authorized operator/provider can implement the following SmartConvert gateway protocol around an official or licensed API. These routes belong to **your reviewed gateway**, not to BetRelay, Betloy or a bookmaker website. Do not send this protocol to an arbitrary provider URL and assume it is supported.

Every operation is HTTPS POST with server-side Bearer authentication, a `version: "1"`, `bookmaker`, `region`, and the operation payload. Responses must explicitly include `version: "1"` and `is_mock: false`.

| Route | Request payload | Response |
|---|---|---|
| `/parse` | `code` | `selections`: normalized original selections |
| `/candidates` | `selection`: one normalized selection | `selections`: current destination candidates, or an empty list |
| `/generate` | `selections`, `operation_id` | `code`: the genuine provider-generated share code |

A normalized selection follows [the engine schema](../contracts/internal-v1.openapi.json): sport, competition, home/away, timezone-aware start, native event ID, provenance, period, market, side, exact decimal line, explicit settlement rules and odds. Team totals also require `subject` identifying home/away. Player markets require player identity and statistic. Corners/cards require the counting statistic. Missing IDs or settlement meaning must be rejected, never synthesized. Provenance must start with the adapter identifier.

The Python adapter re-imports each generated code and compares the full multiset of events, team identities, exact kickoff timestamps, native destination IDs, market, side, period, lines, subjects, statistics and settlement rules. Missing, extra or altered selections fail verification. A generation timeout or unreadable generated slip becomes an unknown outcome, retaining the reservation for support reconciliation. There is no automatic bet placement or stake parameter.

Configure a **private**, ignored JSON file using `SMARTCONVERT_ADAPTERS_FILE`:

```json
[
  {
    "id": "partner-ng",
    "name": "Authorized partner Nigeria",
    "url": "https://your-reviewed-gateway.example/smartconvert",
    "key_env": "SMARTCONVERT_PROVIDER_PARTNER_NG",
    "environment": "live",
    "region": "ng",
    "authorization_ref": "your-private-written-permission-reference",
    "evidence_file": "data/integration-evidence/partner-ng.json",
    "import_capable": true,
    "matching_capable": true,
    "export_capable": true,
    "markets": ["1X2", "totals"]
  }
]
```

This is an example configuration, not a working integration. Keep its credentials in the private environment. Add multiple independent gateway adapters/providers as needed; one failing provider does not stop others. Current adapter IDs are unique, so use distinct IDs for distinct regional/provider installations. Registry support records distinguish countries and providers.

## Live acceptance

Run only after reviewing the gateway, confirming commercial integration permission and allowing non-staking code generation against the selected live provider:

```sh
./scripts/test-integrations.sh --live \
  --source source-ng --destination partner-ng \
  --code-stdin --authorize-code-generation
```

Supply an actual booking code on stdin. The verifier refuses demo codes and uncertain/partial matches before generation. It verifies the generated code through re-import, writes private signed evidence, and prints no booking codes or keys. The evidence is bound to the adapter configuration and region and expires after seven days. It contains only hashes and verification metadata. A source-only check cannot certify source generation; destination generation and matching are enabled only when those operations were verified. Move previous evidence privately before creating new evidence; it is never silently overwritten.

A matching-only adapter can expose `import_capable=false`, `export_capable=false`, `matching_capable=true`, but independent acceptance evidence for its event/matching data is still required. Use `--matching-only` instead of `--authorize-code-generation` to verify a live selection-viewing destination without generating a code. This independently re-fetches current candidates, certifies only matching, and leaves import/generation disabled unless those operations were separately verified. Local Demo View tests the selection-only workflow without making a live claim.

For containers, mount the private adapter specifications and signed evidence read-only using a private Compose override, and configure their container paths. The engine has outbound provider networking but no published port. Gateway credentials must be passed only to the engine in that private override. Never include private configuration in the build context.

Restart the engine after configuration changes. The Go API rechecks the authenticated engine's current capabilities, registry enablement, user region and saved receipt. In production, fictitious demo conversion is rejected. Complete region-specific commercial/legal launch review, real PostgreSQL recovery drills, hosting and genuine payment/email integrations before launch.
