# Connect a provider account

SmartConvert includes server-side clients for BetRelay, Betloy and MyBetCode.
API keys must be issued from your own provider account. This update does not
create provider accounts or acquire subscriptions. The public catalogue can be
checked without a key at BetRelay and MyBetCode. Authenticated calls need a key.

## Choose the integration

| Provider | Documentation | Current integration scope |
| --- | --- | --- |
| BetRelay | [API reference](https://betrelay.com.ng/api-docs) | Public catalogue, private usage, and conversion/booking client methods. Live writes need the provider's permissions and separate adapter acceptance. |
| Betloy | [API reference](https://betloy.com/api) | Keyed catalogue, usage, decode and conversion client methods. Its documented success envelope is handled independently of its message text. |
| MyBetCode | [API reference](https://mybetcode.com/developers) | Public catalogue, keyed usage and source retrieval. The current documentation says cross-bookmaker fixture resolution is unavailable. |

The code clients are building blocks. They do not provide the complete normalized
event IDs, settlement checks and read-back required to enable a live destination.
Keep the acceptance process in [AUTHORIZED_ADAPTERS.md](AUTHORIZED_ADAPTERS.md).

## Save the key privately

From the project folder, after local setup:

```sh
.venv/bin/python scripts/configure-provider.py --provider betrelay --environment sandbox
```

Use `betloy` or `mybetcode` for those accounts. Enter the key at the hidden prompt;
never put it in command arguments, browser JavaScript, Git, or a chat message.
The helper preserves other application settings and replaces `.env` atomically
with private file permissions. It checks the BetRelay key prefix against the
selected environment. It does not enable write permission or any bookmaker.

For a key with a provider domain allowlist, register your actual app origin in
the provider dashboard and pass the same origin using `--origin`. HTTPS is
required for remote origins; HTTP loopback is accepted for local development.
The configured origin is sent on provider requests. Configuration is read as data;
the helper never sources `.env` as shell commands.

Restart the managed local services after a key change:

```sh
./scripts/run-local.sh --restart --detach
```

## Test before enabling discovery

Sign in as your SmartConvert super-admin and open **Provider access**. Save the
environment matching your private key, then choose **Test API connection**.
Testing also works when catalogue discovery is disabled. It reads the catalogue
and, when a key is present, account usage. Separate catalogue/authentication
results, a timestamp, and available numeric quota fields appear in the dashboard.

Reports distinguish missing keys, rejected credentials, configuration problems,
exhausted quota, rate limiting, unavailable endpoints and malformed responses.
Raw responses and credentials are omitted. A saved snapshot survives reload;
changing provider settings clears the previous snapshot. Checks never create
codes, enable bookmakers, or consume SmartConvert credits. Provider usage calls
remain subject to that provider's account terms and limits.

For private terminal diagnostics:

```sh
.venv/bin/python scripts/check-providers.py
.venv/bin/python scripts/check-providers.py --provider mybetcode --json
```

Exit status `1` means at least one provider needs configuration or attention.
`AUTHENTICATED_UNVERIFIED` means catalogue and usage requests succeeded. Every
report keeps `live_verified` false. Live conversions must pass the separate
authorized-adapter acceptance and generated-code read-back checks.

## Verification recorded on 16 October 2026

Read-only public checks returned 34 regional catalogue entries from BetRelay
and 49 from MyBetCode. The counts describe that response snapshot. Betloy needs
a key before catalogue/authentication checking. No account-issued provider key was
available for an authenticated check or live conversion during this update.

Local tests cover success/failure envelopes, private key handling, origin and
environment validation, diagnostic redaction, owner-only access, stored reports,
unchanged credits/capabilities, and malformed write outcomes. Browser checks use
the actual Go-to-Python missing-key flow without an external API call.
