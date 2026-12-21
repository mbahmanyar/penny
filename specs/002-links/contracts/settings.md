# Contract: Settings

One setting is added to those of [001](../../001-foundation/contracts/settings.md).

| Name | Required | Default | Rules |
| --- | --- | --- | --- |
| `ROOT_REDIRECT_URL` | No | The dashboard | Where `/` leads. A complete `http` or `https` address of at most 2,048 characters, not on the host in `BASE_URL` |

It is checked with the same rules as a link's destination. An invalid value stops start-up and is listed with the other problems. It is
passed to the app in `compose.yaml` and described in `.env.example`.
