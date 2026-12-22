# Contract: Settings

Two optional settings are added to those of [001](../../001-foundation/contracts/settings.md),
[002](../../002-links/contracts/settings.md) and [003](../../003-qr-expiry-password/contracts/settings.md).

| Name | Required | Default | Rules |
| --- | --- | --- | --- |
| `COUNTRY_HEADER` | No | `CF-IPCountry` with `PROXY_PROVIDER=cloudflare`, otherwise none | The name of a header with a two-letter country code. Refused without a visitor-address header, because Penny then trusts no proxy |
| `GEOIP_DB_PATH` | No | None | A GeoLite2 Country file (`.mmdb`), as seen inside the container |

- The country header counts only when the connection comes from `TRUSTED_PROXIES`.
- If the file in `GEOIP_DB_PATH` cannot be read, Penny starts without it and logs one warning with the name of the setting.
- The file is read at start-up. After an update, restart `app`.
- `TIMEZONE` from 003 now also decides where days begin in all figures.

`compose.yaml` passes both on and mounts `${GEOIP_DIR:-./geoip}` as `/geoip`, read-only, like the brand folder. `GEOIP_DIR` is for
Compose only. `.env.example` describes all three.
