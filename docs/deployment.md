# Putting Penny on a server

Penny speaks plain HTTP. On a public server, something in front of it must provide HTTPS: the supplied Caddy, or a reverse proxy
that you already have. A CDN can sit in front of either.

Set `BASE_URL` to the public address, for example `https://links.example.com`. The dashboard then
answers on that host only. Short links answer on every host that reaches the server; see [Changing the domain](#changing-the-domain).

## Which setup is yours?

| In front of Penny | Section |
| --- | --- |
| Nothing yet | [Supplied Caddy](#supplied-caddy) |
| A reverse proxy on the same server | [Existing reverse proxy](#existing-reverse-proxy) |
| Dokploy | [Dokploy](#dokploy) |
| A CDN and a reverse proxy | [CDN and reverse proxy](#cdn-and-reverse-proxy) |
| Only a CDN | [CDN alone](#cdn-alone) |

## Why the proxy settings matter

Penny limits failed logins per visitor address. Behind a proxy, every request comes from the proxy, so Penny must read the visitor's
address from a header. Anyone can send such a header, so Penny believes it only from the addresses in `TRUSTED_PROXIES`.

- **Set too narrowly or not at all**: all visitors share one limit, so a stranger could stop everyone from logging in. Unique
  visitors are far too low, and countries are missing or wrong. Penny logs a warning when it sees a forwarding header that it does
  not use.
- **Set too widely**: visitors could fake their address. List only the ranges that your proxy or CDN connects from.

## Supplied Caddy

Use this only if nothing else on the server uses ports 80 and 443.

1. Point the domain at the server.
2. In `.env`:

   ```sh
   BASE_URL=https://links.example.com
   COMPOSE_PROFILES=caddy
   CLIENT_IP_HEADER=X-Forwarded-For
   TRUSTED_PROXIES=172.30.250.0/24
   ```

   If you changed `NETWORK_RANGE`, use the same range for `TRUSTED_PROXIES`.
3. Run `docker compose up -d --wait`. Caddy gets the certificate and renews it by itself.

## Existing reverse proxy

Leave `COMPOSE_PROFILES` out. Penny then uses neither port 80 nor 443.

The proxy must:

- pass on the original `Host` header, or Penny refuses the request;
- add the visitor's address to `X-Forwarded-For`.

**A proxy installed on the server itself** forwards to `127.0.0.1:8080`. Its requests reach Penny through Docker's gateway, so trust
Penny's own network:

```sh
CLIENT_IP_HEADER=X-Forwarded-For
TRUSTED_PROXIES=172.30.250.0/24
```

For nginx, the two header rules are:

```nginx
proxy_set_header Host $http_host;
proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
```

**A proxy in a container** needs a Docker network that it shares with Penny's `app` service. It forwards to `app`, port `8080`. Find
the range of that network, and use it for `TRUSTED_PROXIES`:

```sh
docker network inspect -f '{{range .IPAM.Config}}{{.Subnet}} {{end}}' NAME_OF_THE_NETWORK
```

## Dokploy

Dokploy runs Traefik on ports 80 and 443, so leave Caddy off.

1. On the server, find the range of Dokploy's network:

   ```sh
   docker network inspect -f '{{range .IPAM.Config}}{{.Subnet}} {{end}}' dokploy-network
   ```

2. In Dokploy, create a **Compose** service of the type **Docker Compose**. Choose your Git repository and branch, and set the
   Compose path to `./compose.yaml`.
3. Add the settings in the service's **Environment** tab:

   ```sh
   BASE_URL=https://links.example.com
   POSTGRES_PASSWORD=a-long-value-of-letters-and-digits
   CLIENT_IP_HEADER=X-Forwarded-For
   TRUSTED_PROXIES=the range from step 1
   ```

   If port 8080 is taken on the server, also set `PUBLISH_ADDR`, for example to `127.0.0.1:18080`.
4. In the **Domains** tab, add your domain for the service `app` with container port `8080`. Turn on HTTPS and choose a certificate
   provider. Dokploy connects `app` to its network by itself.
5. Deploy. Dokploy applies domain changes only when you deploy again.
6. Find the setup token in the log of `app`, then open your domain.

If you turn on **Isolated Deployments**, Dokploy uses a separate network for Penny. Find its name with `docker network ls`, and use
that network's range for `TRUSTED_PROXIES`.

**Logo**: Dokploy empties the repository folder on each deployment, so do not put a logo in `brand`. In **Advanced > Mounts**, create
a File Mount with the path `brand/logo.svg` and the contents of your SVG file. Then set:

```sh
BRAND_DIR=../files/brand
BRAND_LOGO_PATH=/brand/logo.svg
```

These steps follow Dokploy's documentation on [Compose domains](https://docs.dokploy.com/docs/core/docker-compose/domains),
[networks](https://docs.dokploy.com/docs/core/networks) and
[mounts](https://docs.dokploy.com/docs/core/troubleshooting/volumes-mounts), read in December 2026.

## CDN and reverse proxy

This is the recommended way to use a CDN. The proxy provides HTTPS between the CDN and your server.

Start with one of the setups above and keep its `TRUSTED_PROXIES`: Penny's requests still come from the local proxy. Then change the
header.

**Cloudflare**: remove `CLIENT_IP_HEADER` and add:

```sh
PROXY_PROVIDER=cloudflare
```

**ArvanCloud**: its header is not confirmed yet, so Penny asks you to name it. Check with a test request through the CDN which header
holds the visitor's address.

```sh
PROXY_PROVIDER=arvancloud
CLIENT_IP_HEADER=NAME_OF_THE_HEADER
```

**Important**: ports 80 and 443 must accept traffic only from the CDN. Otherwise someone could connect to your server directly and
fake the header. Use your hosting provider's firewall with the CDN's published ranges, because ports that Docker publishes can bypass
a firewall on the server itself.

- Cloudflare: <https://www.cloudflare.com/ips-v4> and <https://www.cloudflare.com/ips-v6>
- ArvanCloud: <https://www.arvancloud.ir/en/ips.txt>

These ranges can change, so check them from time to time.

## CDN alone

Without a local proxy, traffic between the CDN and your server is not encrypted, and it includes passwords. HTTPS to the server needs
a local proxy, so prefer the setup above.

If you accept this, publish Penny on the port the CDN connects to, and trust the CDN's own ranges:

```sh
PUBLISH_ADDR=0.0.0.0:80
PROXY_PROVIDER=cloudflare
TRUSTED_PROXIES=every range from the CDN's list, separated by commas
```

Allow only those ranges in the firewall here too.

## CDN settings to check

- **Caching**: off for everything except `/static`. A cached page could show old data, or someone else's. A short link that the
  CDN answers from its cache never reaches Penny, so its clicks are not counted and a new destination has no effect. Penny tells
  CDNs not to cache, so add no rule that overrides this.
- **Browser challenges**: off for short links. They break link previews and programs.
- **HTTPS to the server**: on, with the certificate checked. Cloudflare calls this "Full (strict)".

## Visitors' countries

Penny takes a visitor's country from a header that your CDN sets, or else looks up the visitor's address in a GeoLite2 database.
With neither, the country is "Unknown", and everything else works. The country is noted when the click happens, so setting this up
later does not change earlier clicks.

### From Cloudflare

With `PROXY_PROVIDER=cloudflare`, Penny reads the `CF-IPCountry` header. Turn it on at Cloudflare with the Managed Transform "Add
visitor location headers" (recommended), or else with **Network > IP Geolocation**. Do not count on it being on already: without
Cloudflare setting it, a visitor might be able to send a country of their own.

### From another CDN or proxy

Name its header with the two-letter country code:

```sh
COUNTRY_HEADER=X-Country-Code
```

Set it only if the CDN or proxy sets this header itself on every request; otherwise visitors could choose their own country. Like
the visitor's address, the header counts only from `TRUSTED_PROXIES`, so it needs the proxy settings above.

### From a GeoLite2 database

The free GeoLite2 Country database comes from MaxMind. Behind a proxy or CDN, the lookup also needs the proxy settings above, or
Penny looks up the proxy's address.

1. [Sign up for GeoLite](https://dev.maxmind.com/geoip/geolite2-free-geolocation-data/) for free, then create a license key. Read
   the current terms there. They require you to credit MaxMind, for example with "This product includes GeoLite Data created by
   MaxMind, available from https://www.maxmind.com". Penny's pages do not show this, so decide where to give it.
2. On the server, create the file `~/geoipupdate.env` with an editor. It is outside Penny's folder, and the key never appears in
   your shell history.

   ```sh
   GEOIPUPDATE_ACCOUNT_ID=YOUR_ACCOUNT_ID
   GEOIPUPDATE_LICENSE_KEY=YOUR_LICENSE_KEY
   GEOIPUPDATE_EDITION_IDS=GeoLite2-Country
   ```

   Keep it to yourself with `chmod 600 ~/geoipupdate.env`.
3. In Penny's folder, download the database with MaxMind's `geoipupdate` image. It runs once and exits.

   ```sh
   docker run --rm --env-file ~/geoipupdate.env -v "$PWD/geoip:/usr/share/GeoIP" ghcr.io/maxmind/geoipupdate
   ```

4. Penny runs as user 10001, so everyone must be able to read the file. Check with `ls -l geoip`. If the line of the file does not
   start with `-rw-r--r--`, run `sudo chmod 644 geoip/GeoLite2-Country.mmdb`, and look again after later downloads.
5. In `.env`, add:

   ```sh
   GEOIP_DB_PATH=/geoip/GeoLite2-Country.mmdb
   ```

6. Run `docker compose up -d --wait`, which starts Penny again with the new setting. If `docker compose logs app` has a warning
   about `GEOIP_DB_PATH`, Penny cannot use the file, and the warning says why.

**Updating**: run the command of step 3 again, then `docker compose restart app`, because Penny reads the file only when it starts.
Schedule both, for example once a week. MaxMind allows at most 30 downloads a day, and requires old databases to be deleted within
30 days of a new release. So update at least every 30 days, and delete any copies of older files.

### The database on Dokploy

Dokploy empties the repository folder on each deployment, so keep the file outside it. Its File Mounts hold text, so they do not
suit this file. We have not tried these steps on a Dokploy server, so check each one.

1. Get a license key and create `~/geoipupdate.env` as in steps 1 and 2 above.
2. In the service's **Environment** tab, add these settings, and deploy:

   ```sh
   GEOIP_DB_PATH=/geoip/GeoLite2-Country.mmdb
   GEOIP_DIR=../files/geoip
   ```

3. Find the folder on the server that the app sees as `/geoip`. `docker ps` lists the names of the containers.

   ```sh
   docker inspect -f '{{range .Mounts}}{{if eq .Destination "/geoip"}}{{.Source}}{{end}}{{end}}' NAME_OF_THE_APP_CONTAINER
   ```

4. Download the database into that folder, check that everyone can read it as in step 4 above, and restart the app:

   ```sh
   docker run --rm --env-file ~/geoipupdate.env -v "THE_FOLDER_FROM_STEP_3:/usr/share/GeoIP" ghcr.io/maxmind/geoipupdate
   docker restart NAME_OF_THE_APP_CONTAINER
   ```

5. Deploy once more. Check that the file is still in the folder, and that the log of `app` has no warning about `GEOIP_DB_PATH`.

To update, repeat step 4.

## Time zone

Set `TIMEZONE` in `.env` to the time zone that your team works in, such as `Europe/Berlin`, before anyone sets an expiry. Expiry
times are entered and shown in it, days and hours in the click figures begin by it, and it defaults to UTC.

Changing it later does not move existing expiries: they stay at the same moment and are shown in the new time zone. Past clicks
keep their moment too, but are grouped into the new days and hours. So the figures of a day can differ from what you saw before,
and unique visitors of earlier days may change slightly.

## Changing the domain

QR codes contain the domain. Choose the domain before printing anything, because a printed code leads there for as long as the
paper exists.

Set `BASE_URL` to the new address and start Penny again. New short addresses use it, and everyone has to log in once more.

Links on the old domain keep working as long as it still points to the server, so keep it registered and leave it in your proxy and
CDN. This matters most for anything printed. The dashboard does not open on the old domain.

The supplied Caddy answers only for `BASE_URL`. To keep an old domain, add it to the line with the address in `Caddyfile`, after a
comma: `{$BASE_URL}, https://old.example.com {`.

## Deleting old clicks

Penny keeps clicks until you delete them. Deleting cannot be undone, so back up the database first. In Penny's folder, run:

```sh
docker compose exec -T postgres pg_dump -U penny -d penny -Fc > penny-before-cleanup.dump
```

The backup holds all of Penny's data, including password hashes: keep it private, and delete it when you no longer need it. Then
delete the old clicks, here those older than 12 months:

```sh
docker compose exec postgres psql -U penny -d penny -c "DELETE FROM clicks WHERE ts < now() - interval '12 months'"
```

The figures and CSV files no longer hold these clicks. The total in the "Clicks" column of the list stays as it is.

On Dokploy, start the two commands with `docker exec NAME_OF_THE_DATABASE_CONTAINER` instead of `docker compose exec -T postgres`
and `docker compose exec postgres`.

## Check that it works

1. Open your domain and log in.
2. Look for a warning about a forwarding header:

   ```sh
   docker compose logs app | grep WARN
   ```

   If there is one, `TRUSTED_PROXIES` does not include the address your proxy connects from, or the header has another name.
