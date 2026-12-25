# Contract: Settings

One optional setting is added to those of [001](../../001-foundation/contracts/settings.md),
[002](../../002-links/contracts/settings.md) and [003](../../003-qr-expiry-password/contracts/settings.md).

| Name | Required | Default | Rules |
| --- | --- | --- | --- |
| `COUNTRY_HEADER` | No | `CF-IPCountry` with `PROXY_PROVIDER=cloudflare`, otherwise none | The name of a header with a two-letter country code. Refused without a visitor-address header, because Penny then trusts no proxy |

- The country header counts only when the connection comes from `TRUSTED_PROXIES`.
- `TIMEZONE` from 003 now also decides where days begin in all figures.

`compose.yaml` passes it on, and `.env.example` describes it.
