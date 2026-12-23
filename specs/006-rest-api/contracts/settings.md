# Contract: Settings

One optional setting is added to those of [001](../../001-foundation/contracts/settings.md), [002](../../002-links/contracts/settings.md),
[003](../../003-qr-expiry-password/contracts/settings.md) and [005](../../005-analytics/contracts/settings.md).

| Name | Required | Default | Rules |
| --- | --- | --- | --- |
| `API_RATE_LIMIT` | No | `120` | Requests per minute for each API key. A whole number from 1 up; anything else stops startup |

`compose.yaml` passes it on, and `.env.example` describes it. `TIMEZONE` now also decides when the last day of a key is over.
