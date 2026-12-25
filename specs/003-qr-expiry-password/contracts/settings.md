# Contract: Settings

One setting is added to those of [001](../../001-foundation/contracts/settings.md) and [002](../../002-links/contracts/settings.md).

| Name | Required | Default | Rules |
| --- | --- | --- | --- |
| `TIMEZONE` | No | `UTC` | An IANA time zone name, such as `Europe/Berlin`. `Local` is refused |

It sets how times are entered and shown. Expiry times are stored as moments, so changing it later does not change when any link
expires. An unknown name stops start-up and is listed with the other problems. It is passed to the app in `compose.yaml` and
described in `.env.example`.
