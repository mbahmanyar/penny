# Contract: Settings

Settings are environment variables, documented in `.env.example`. Penny checks them all at start-up and lists every problem in
one message, without printing values that may be secret.

## Penny

| Name | Required | Default | Rules |
| --- | --- | --- | --- |
| `BASE_URL` | Yes | | `http` or `https`, host and optional port; no path |
| `DATABASE_URL` | Yes | Built by Compose | Postgres connection URL; never printed |
| `LISTEN_ADDR` | No | `:8080` | Address and port |
| `PROXY_PROVIDER` | No | `none` | `none`, `cloudflare` or `arvancloud` |
| `CLIENT_IP_HEADER` | For `arvancloud` | Preset | Overrides the preset's header name |
| `TRUSTED_PROXIES` | With a provider or header | | IP ranges separated by commas |
| `BRAND_ACCENT_COLOR` | No | Neutral | `#rrggbb` |
| `BRAND_LOGO_PATH` | No | Penny's name | PNG or SVG. If unreadable, Penny logs a warning and shows its name |

## Compose only

| Name | Required | Rules |
| --- | --- | --- |
| `POSTGRES_PASSWORD` | Yes | Letters and digits only, because it becomes part of a URL |
| `PUBLISH_ADDR` | No | Where the app is reachable on the server; default `127.0.0.1:8080` |
| `NETWORK_RANGE` | No | Address range of Penny's own Docker network, in case the default is taken |
| `BRAND_DIR` | No | Folder that the app sees as `/brand`; default `./brand`. Dokploy empties the repository folder, so it needs another one |
| `COMPOSE_PROFILES` | No | `caddy` turns on the supplied HTTPS proxy; leave empty when the server has its own |

## Address rules

| `PROXY_PROVIDER` | `CLIENT_IP_HEADER` | `TRUSTED_PROXIES` | Result |
| --- | --- | --- | --- |
| `none` | Empty | Empty | Connection address |
| `none` | Set | Set | That header, for a local proxy |
| `cloudflare` | Empty | Set | `CF-Connecting-IP` |
| `cloudflare` | Set | Set | The given header |
| `arvancloud` | Set | Set | The given header |
| `arvancloud` | Empty | Any | Refuses to start |
| Any provider or header | | Empty | Refuses to start |
| `none` | Empty | Set | Refuses to start |

## Common setups

| In front of Penny | Settings |
| --- | --- |
| Nothing (local use) | None |
| Supplied Caddy | `COMPOSE_PROFILES=caddy`, `CLIENT_IP_HEADER=X-Forwarded-For`, `TRUSTED_PROXIES` set to `NETWORK_RANGE` |
| Existing proxy, such as Dokploy's | `CLIENT_IP_HEADER=X-Forwarded-For`, `TRUSTED_PROXIES` set to the range that proxy connects from |
| Cloudflare, then either proxy | `PROXY_PROVIDER=cloudflare`, `TRUSTED_PROXIES` set to the local proxy's range |

In the last case the local proxy must accept traffic only from the CDN's ranges.

The country header, GeoLite2, time zone and root redirect settings are added by later features.
