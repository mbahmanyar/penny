# Putting Penny on a server

Penny speaks plain HTTP and brings no proxy of its own. On a public server, a reverse proxy in front of it must provide HTTPS:
your own, such as nginx, or the one of your hosting panel. A CDN can sit in front of that.

Set `BASE_URL` to the public address, for example `https://links.example.com`. The dashboard then
answers on that host only. Short links answer on every host that reaches the server; see [Changing the domain](#changing-the-domain).

## Which setup is yours?

| In front of Penny | Section |
| --- | --- |
| A reverse proxy on the server, or nothing yet | [Existing reverse proxy](#existing-reverse-proxy) |
| A hosting panel | [Hosting panels](#hosting-panels) |
| A CDN and a reverse proxy | [CDN and reverse proxy](#cdn-and-reverse-proxy) |
| Only a CDN | [CDN alone](#cdn-alone) |

## Why the proxy settings matter

Penny limits failed logins per visitor address. Behind a proxy, every request comes from the proxy, so Penny must read the visitor's
address from a header. Anyone can send such a header, so Penny believes it only from the addresses in `TRUSTED_PROXIES`.

- **Set too narrowly or not at all**: all visitors share one limit, so a stranger could stop everyone from logging in. Unique
  visitors are far too low, and countries are missing or wrong. Penny logs a warning when it sees a forwarding header that it does
  not use.
- **Set too widely**: visitors could fake their address. List only the ranges that your proxy or CDN connects from.

## Existing reverse proxy

Any reverse proxy will do. It must:

- provide HTTPS with a certificate for the domain in `BASE_URL`;
- pass on the original `Host` header, or Penny refuses the request;
- add the visitor's address to `X-Forwarded-For`;
- forward to `127.0.0.1:8080`, or to `app`, port `8080`, on a shared Docker network.

Penny itself uses neither port 80 nor 443.

### A proxy on the same server

A proxy installed on the server itself forwards to `127.0.0.1:8080`. Its requests reach Penny through Docker's gateway, so trust
Penny's own network. In `.env`:

```sh
BASE_URL=https://links.example.com
CLIENT_IP_HEADER=X-Forwarded-For
TRUSTED_PROXIES=172.30.250.0/24
```

If you changed `NETWORK_RANGE`, use the same range for `TRUSTED_PROXIES`. Then run `docker compose up -d --wait`.

### Example with nginx

1. Point the domain at the server, and let ports 80 and 443 through its firewall.
2. Get a certificate for the domain. Let's Encrypt gives them free of charge, and its program Certbot fetches and renews
   them. With Certbot and its nginx plugin installed (on Debian and Ubuntu, the packages `certbot` and `python3-certbot-nginx`)
   and nginx running:

   ```sh
   sudo certbot certonly --nginx -d links.example.com --deploy-hook "systemctl reload nginx"
   ```

   A certificate from elsewhere works too: put its paths into the two `ssl_` lines below.
3. Save this as `/etc/nginx/conf.d/penny.conf`, with your domain in place of `links.example.com`:

   ```nginx
   # HTTP only sends people on to HTTPS.
   server {
       listen 80;
       listen [::]:80;
       server_name links.example.com;

       access_log off;
       error_log /var/log/nginx/error.log crit;

       return 301 https://$host$request_uri;
   }

   server {
       listen 443 ssl;
       listen [::]:443 ssl;
       server_name links.example.com;

       ssl_certificate     /etc/letsencrypt/live/links.example.com/fullchain.pem;
       ssl_certificate_key /etc/letsencrypt/live/links.example.com/privkey.pem;

       # nginx's logs would hold visitors' addresses.
       access_log off;
       error_log /var/log/nginx/error.log crit;

       location / {
           proxy_pass http://127.0.0.1:8080;
           proxy_set_header Host $http_host;
           proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
       }
   }
   ```

4. Check the file and load it:

   ```sh
   sudo nginx -t && sudo systemctl reload nginx
   ```

### A proxy in a container

A proxy in a container needs a Docker network that it shares with Penny's `app` service. It forwards to `app`, port `8080`. Find
the range of that network, and use it for `TRUSTED_PROXIES`:

```sh
docker network inspect -f '{{range .IPAM.Config}}{{.Subnet}} {{end}}' NAME_OF_THE_NETWORK
```

## Hosting panels

A hosting panel usually runs its own reverse proxy on ports 80 and 443, and starts Penny from your Git repository as a Docker
Compose project. The names of its screens differ from panel to panel.

1. On the server, find the panel's network with `docker network ls`, and then its range:

   ```sh
   docker network inspect -f '{{range .IPAM.Config}}{{.Subnet}} {{end}}' NAME_OF_THE_PANELS_NETWORK
   ```

2. In the panel, create a Docker Compose project from your Git repository and branch, and set the Compose path to
   `./compose.yaml`.
3. Add the settings in the panel:

   ```sh
   BASE_URL=https://links.example.com
   POSTGRES_PASSWORD=a-long-value-of-letters-and-digits
   CLIENT_IP_HEADER=X-Forwarded-For
   TRUSTED_PROXIES=the range from step 1
   ```

   If port 8080 is taken on the server, also set `PUBLISH_ADDR`, for example to `127.0.0.1:18080`.
4. Add your domain for the service `app` with container port `8080`, and turn on HTTPS with a certificate. The panel's proxy must
   be on a network with `app`: most panels connect it by themselves.
5. Deploy. Some panels apply a changed domain only at the next deployment.
6. Find the setup token in the log of `app`, then open your domain.

**A separate network**: if the panel puts Penny on a network of its own, that network has another range. Find its name with
`docker network ls`, and use its range for `TRUSTED_PROXIES`.

**Logo**: a panel may empty or replace the repository folder on each deployment, so do not put a logo in `brand`. Keep it in a
folder outside the repository folder, and point `BRAND_DIR` there:

```sh
BRAND_DIR=/srv/penny-brand
BRAND_LOGO_PATH=/brand/logo.svg
```

**Commands**: this guide and the `README.md` use `docker compose`, which needs Penny's folder and settings. Under a panel, use
`docker exec` with the name of the container, which `docker ps` shows, in place of `docker compose exec`, and
`docker logs NAME_OF_THE_APP_CONTAINER` in place of `docker compose logs app`. For example:

```sh
docker exec NAME_OF_THE_APP_CONTAINER penny admin reset-password name@example.com
```

## CDN and reverse proxy

This is the recommended way to use a CDN. The proxy provides HTTPS between the CDN and your server.

Start with one of the setups above and keep its `TRUSTED_PROXIES`: Penny's requests still come from the local proxy. Then change the
header.

**Cloudflare**: remove `CLIENT_IP_HEADER` and add:

```sh
PROXY_PROVIDER=cloudflare
```

**Another CDN**: leave `PROXY_PROVIDER` out, and set `CLIENT_IP_HEADER` to the header in which that CDN sends the visitor's
address. The CDN's documentation names it.

```sh
CLIENT_IP_HEADER=NAME_OF_THE_HEADER
```

Do not leave it at `X-Forwarded-For` while you trust only the local range. Penny takes the last address in that header that is not
a trusted proxy's, and that is the one your proxy added: the CDN's server. Penny would take that server for the visitor, so many
people would share one login limit. If your CDN sends the address only in `X-Forwarded-For`, keep that header and add all of the
CDN's ranges to `TRUSTED_PROXIES`, after the local one and separated by commas.

**Important**: ports 80 and 443 must accept traffic only from the CDN. Otherwise someone could connect to your server directly and
fake the header. Use your hosting provider's firewall with the CDN's published ranges, because ports that Docker publishes can bypass
a firewall on the server itself.

- Cloudflare: <https://www.cloudflare.com/ips-v4> and <https://www.cloudflare.com/ips-v6>
- Another CDN: the list that it publishes.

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

With another CDN, set `CLIENT_IP_HEADER` to its header in place of `PROXY_PROVIDER`.

Allow only those ranges in the firewall here too.

## CDN settings to check

- **Caching**: off for everything except `/static`. A cached page could show old data, or someone else's. A short link that the
  CDN answers from its cache never reaches Penny, so its clicks are not counted and a new destination has no effect. Penny tells
  CDNs not to cache, so add no rule that overrides this. Never cache `/api/`: its answers belong to one key.
- **Browser challenges**: off for short links and for `/api/`. They break link previews and programs, which cannot solve them.
- **HTTPS to the server**: on, with the certificate checked. Cloudflare calls this "Full (strict)".

## Visitors' countries

Penny takes a visitor's country from a header that your CDN sets. Without one, everything else works, and the pages show no
countries. The country is noted when the click happens, so setting this up later does not change earlier clicks.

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

## Time zone

Set `TIMEZONE` in `.env` to the time zone that your team works in, such as `Europe/Berlin`, before anyone sets an expiry. Expiry
times are entered and shown in it, days and hours in the click figures begin by it, and it defaults to UTC.

Changing it later does not move existing expiries: they stay at the same moment and are shown in the new time zone. Past clicks
keep their moment too, but are grouped into the new days and hours. So the figures of a day can differ from what you saw before,
and unique visitors of earlier days may change slightly. The last day of an API key also ends in this time zone, so a change moves
the moment when the key stops working.

## Changing the domain

QR codes contain the domain. Choose the domain before printing anything, because a printed code leads there for as long as the
paper exists.

Set `BASE_URL` to the new address and run `docker compose up -d` again, or deploy again in your hosting panel.
`docker compose restart` would keep the old address. New short addresses use the new one, and everyone has to log in once more.

Links on the old domain keep working as long as it still points to the server, so keep it registered and leave it in your proxy and
CDN. This matters most for anything printed. The dashboard does not open on the old domain.

Your proxy must still answer for the old domain, with a certificate for it. In the nginx example, add the old domain to both
`server_name` lines, after a space, and use a certificate that covers both domains:

```sh
sudo certbot certonly --nginx --cert-name links.example.com -d links.example.com -d old.example.com \
  --deploy-hook "systemctl reload nginx"
sudo nginx -t && sudo systemctl reload nginx
```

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

Under a hosting panel, start the two commands with `docker exec NAME_OF_THE_DATABASE_CONTAINER` in place of
`docker compose exec -T postgres` and `docker compose exec postgres`.

## Check that it works

1. Open your domain and log in.
2. Look for a warning about a forwarding header:

   ```sh
   docker compose logs app | grep WARN
   ```

   If there is one, `TRUSTED_PROXIES` does not include the address your proxy connects from, or the header has another name.

## Updating

Read this before you get a newer version of Penny.

### Before updating to 1.0.0

Version 1.0.0 no longer brings an HTTPS proxy, and `PROXY_PROVIDER` allows only `none` and `cloudflare`. Make these changes while
the older version is still running, which already understands them. Otherwise the new version can refuse to start, or nothing
provides HTTPS any more.

**1. If `PROXY_PROVIDER` names a CDN other than `cloudflare`**

1. Remove the `PROXY_PROVIDER` line. Keep `CLIENT_IP_HEADER`, `COUNTRY_HEADER` and `TRUSTED_PROXIES` as they are.
2. Run `docker compose up -d`, or deploy again in your hosting panel.
3. Log in, and look for a warning about a forwarding header. There should be none:

   ```sh
   docker compose logs app | grep WARN
   ```

**2. If `COMPOSE_PROFILES=caddy` is set**

Another reverse proxy has to take over, as described in [Existing reverse proxy](#existing-reverse-proxy). One on the same server
needs no other settings of Penny than the supplied proxy did. Links do not work in the seconds between stopping the one and
starting the other, because both need ports 80 and 443. So have the new proxy ready with its certificate first.

1. Install the new proxy. While Caddy holds ports 80 and 443, the new one cannot start yet, and Certbot cannot use them. So for
   nginx, borrow Caddy's certificate. In Penny's folder:

   ```sh
   sudo docker compose cp caddy:/data/caddy/certificates /etc/nginx/from-caddy
   sudo find /etc/nginx/from-caddy -name 'links.example.com.*'
   ```

2. Save the nginx example from above, with the paths of the `.crt` and `.key` files that you found in `ssl_certificate` and
   `ssl_certificate_key`. Check it with `sudo nginx -t`.
3. Switch over:

   ```sh
   docker compose stop caddy
   sudo systemctl restart nginx
   ```

4. Open a short link to see that it works. Then remove the `COMPOSE_PROFILES=caddy` line from `.env`.
5. Nothing renews the borrowed certificate. Get one of your own now, as in step 2 of the example, put its paths into the two
   `ssl_` lines again, run `sudo nginx -t && sudo systemctl reload nginx`, and delete `/etc/nginx/from-caddy`.
