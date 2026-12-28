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

   If port 8080 is taken on the server, also set `PUBLISH_ADDR`, for example to `127.0.0.1:18080`. Keep the address in front of
   the port: a port alone opens Penny to every network.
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

These ranges change now and then, so check them from time to time.

**Without such a firewall**, let nginx refuse everyone else. In the [nginx example](#example-with-nginx), add these lines to the
`server` block that listens on port 443, above `location /`, with one `allow` line for each range of the list, IPv4 and IPv6:

```nginx
    # Only the CDN. Its ranges change now and then.
    allow FIRST_RANGE_OF_THE_LIST;
    allow NEXT_RANGE_OF_THE_LIST;
    deny all;
```

Then run `sudo nginx -t && sudo systemctl reload nginx`. Opened directly, without the CDN, your server must now answer with
`403 Forbidden`:

```sh
curl -sI --resolve links.example.com:443:ADDRESS_OF_YOUR_SERVER https://links.example.com/
```

The block for port 80 needs no such lines, because it only sends people on to HTTPS and never to Penny.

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

## Backups

Whoever loses the database loses every link, and nothing can correct a printed QR code. So make a backup every night, and keep a
copy on another machine.

### Make a backup

In Penny's folder, run:

```sh
sh scripts/backup.sh
```

It writes one file with all of Penny's data to the folder `backups`, checks that the file can be read to its end, and shows its name,
such as `penny-20270115-013000.dump`. The time in the name is in UTC. Links keep working meanwhile.

The script is made for Linux servers. On a computer with Windows, run it in WSL, because it stops with an error in Git Bash.

If something fails, the last line begins with `backup.sh:` and says what. Then nothing older is deleted, and no incomplete file is left
that looks like a backup. A file that ends in `.partial` is never a backup. If one is left, for example after a power cut, you may
delete it while no backup is running.

The script has four settings. It does not read them from `.env`: write them in front of `sh`, as in the examples below.

| Setting | Meaning |
| --- | --- |
| `BACKUP_DIR` | The folder for the backups, with its full path. Without it, `backups` in Penny's folder |
| `BACKUP_COPY_TO` | Where to copy each backup, as `user@host:folder` |
| `BACKUP_KEEP_DAYS` | After how many days a backup on this server is deleted, from 1 to 9999. Without it, 14 |
| `DB_CONTAINER` | The name of the database container, only [under a hosting panel](#backups-under-a-hosting-panel) |

If you run more than one Penny, give each its own `BACKUP_DIR` and its own folder on the other machine. Otherwise they delete each
other's backups, and nobody can tell the files apart.

### Before you print

Everything since the last backup is lost with the server. With a backup every night, that can be a whole day. Penny then no longer knows
the short addresses made since, so someone could take one again, and a code that is already printed would lead to their page. So make an
extra backup before you print, and keep it by giving it another name, here with the name that the script showed. If you have set up
[a copy on another machine](#a-copy-on-another-machine), use the command from its step 5 in place of the first line:

```sh
sh scripts/backup.sh
mv backups/penny-20270115-093000.dump backups/penny-before-print.dump
```

The script only deletes files with names like those that it makes itself. A backup that you renamed stays until you delete it.

### A copy on another machine

The script copies with `ssh` and `scp`. The other machine needs an SSH server, and is called `backup.example.com` here.

Choose the user on Penny's server that will make the backups every night, and always use that one. It must be allowed to use Docker:
if you have to type `sudo` before `docker`, use root. For that, enter `sudo -i` first, and then go back to Penny's folder with `cd`.

1. **On the other machine**, make a user that is there for the backups only, and a folder for this Penny. On Debian and Ubuntu:

   ```sh
   sudo adduser --disabled-password --gecos "" penny-backup
   sudo -u penny-backup mkdir -m 700 /home/penny-backup/.ssh /home/penny-backup/penny
   ```

   Give this user no other rights, because whoever takes over Penny's server can log in as this user too.
2. **On Penny's server**, make a key, and show its public part. The key has no passphrase, because nobody is there at night to enter
   one:

   ```sh
   ssh-keygen -t ed25519 -N "" -f ~/.ssh/id_ed25519
   cat ~/.ssh/id_ed25519.pub
   ```

   If it asks whether to overwrite a key, answer `n`. You can use the key that is there, as long as it has no passphrase.
3. **On the other machine**, allow this key. Put the whole line that `cat` showed in place of `PUBLIC_KEY`. The word `restrict` in
   front of it turns off what a backup does not need, such as forwarding connections:

   ```sh
   echo 'restrict PUBLIC_KEY' | sudo -u penny-backup tee -a /home/penny-backup/.ssh/authorized_keys
   sudo chmod 600 /home/penny-backup/.ssh/authorized_keys
   ```

4. **On Penny's server**, connect once by hand, so that the other machine is known from then on:

   ```sh
   ssh penny-backup@backup.example.com ls -d penny
   ```

   It shows the fingerprint of the other machine and asks whether to continue. Compare it with what
   `ssh-keygen -lf /etc/ssh/ssh_host_ed25519_key.pub` shows on the other machine, and answer `yes` if they are the same. Then it
   shows `penny`. Enter the command again: now it must show `penny` without any question.
5. **On Penny's server**, in Penny's folder, make a backup with a copy:

   ```sh
   BACKUP_COPY_TO=penny-backup@backup.example.com:penny sh scripts/backup.sh
   ```

   The last line now ends with `copied to penny-backup@backup.example.com:penny`.

The folder after the colon must exist, and its name may only have letters, digits and `.` `_` `/` `~` `-`. The script never deletes
copies on the other machine. How long you keep them is up to you, so delete old ones there before the disk is full.

Whoever takes over Penny's server can also delete or change the copies there, because its key logs in as `penny-backup`. So now and
then, make a further copy that this user cannot change, for example with the other machine's own backup, or on a disk that you
unplug afterwards.

### Every night

Cron can start the backup. As the user who made the backup above, enter `crontab -e` and add these two lines at the end, with your
email address, the full path of Penny's folder in place of `/srv/penny` (three times), and your other machine:

```text
MAILTO=name@example.com
30 1 * * * { date; BACKUP_COPY_TO=penny-backup@backup.example.com:penny sh /srv/penny/scripts/backup.sh; } >>/srv/penny/backups/backup.log 2>&1 || echo "The backup of Penny failed. See /srv/penny/backups/backup.log"
```

The second one is a single long line. It makes a backup at 1:30 every night, in the server's time, and adds the date and what the script
said to `backup.log`. The folder `backups` must exist already, which it does after the first backup by hand.

**Somebody has to notice when it fails.** Penny itself sends no messages.

- **By email**: cron sends the sentence at the end of the line to the address in `MAILTO`, and only after a failure. This needs a mail
  program on the server that can send to the outside, such as Postfix; without one, cron throws the message away. To see whether it
  arrives, write `DB_CONTAINER=none` in front of `sh` in the line until the next run, which then fails.
- **By looking**: without email, look once a week. With email, look now and then too, because nobody sends an email if cron does not
  run at all. The last line of the log must begin with `Backup:`, the date above it must be that of the last night, and the
  copy must have arrived:

  ```sh
  tail /srv/penny/backups/backup.log
  ssh penny-backup@backup.example.com ls -l penny
  ```

### Backups under a hosting panel

A panel may empty the repository folder on each deployment, so keep both the script and the backups outside it.

1. On the server, become root with `sudo -i`, and enter `mkdir -p /srv/penny-backup`. Copy the file `scripts/backup.sh` of this repository
   there, as `/srv/penny-backup/backup.sh`.
2. Find the name of the database container with `docker ps`. Its image is `postgres:18-alpine`. If there are several, take the one of
   Penny's project.
3. Make a backup, still as root:

   ```sh
   BACKUP_DIR=/srv/penny-backup/backups DB_CONTAINER=NAME_OF_THE_DATABASE_CONTAINER sh /srv/penny-backup/backup.sh
   ```

4. Set up [a copy on another machine](#a-copy-on-another-machine) with its steps 1 to 4, as root on Penny's server. Then make a backup with
   a copy:

   ```sh
   BACKUP_COPY_TO=penny-backup@backup.example.com:penny BACKUP_DIR=/srv/penny-backup/backups DB_CONTAINER=NAME_OF_THE_DATABASE_CONTAINER sh /srv/penny-backup/backup.sh
   ```

5. Follow [Every night](#every-night) as root, with these two lines:

   ```text
   MAILTO=name@example.com
   30 1 * * * { date; BACKUP_COPY_TO=penny-backup@backup.example.com:penny BACKUP_DIR=/srv/penny-backup/backups DB_CONTAINER=NAME_OF_THE_DATABASE_CONTAINER sh /srv/penny-backup/backup.sh; } >>/srv/penny-backup/backups/backup.log 2>&1 || echo "The backup of Penny failed. See /srv/penny-backup/backups/backup.log"
   ```

Some panels give the container another name on each deployment, and the backup then fails. In that case, let the server look for it: write
`DB_CONTAINER=$(docker ps -q -f name=PART_OF_THE_NAME)` in these commands, with a part of the name that stays the same and that no other
container has.

### What a backup does not hold

A backup holds the database, and that is all links, clicks, users, passwords, API keys and the audit log. It does not hold:

- **Your settings**: the file `.env`, or what you entered in your hosting panel.
- **Your logo**: the file in `brand`, or in the folder that `BRAND_DIR` names.

Keep a copy of both somewhere safe, for example in a password manager, and apart from the backups. Copy them again after a change.

### Keep backups private

A backup holds password hashes, email addresses and all links with their destinations. Only the user who made it can read the file, and
in the example above only the user `penny-backup` can read the copy, apart from the administrators of both machines. Keep it like
that: do not send a backup by email, put it into a repository or into a shared folder, and delete the ones that you no longer need.

## Restoring

The same steps bring Penny back on a new server, and take a Penny that is running back to an earlier backup. **A restore replaces
everything that is in the database now.**

Afterwards, everything is as it was at the moment of the backup. Links, users and clicks added since are gone. What was removed since is
back: users who were removed can log in again, and API keys that were revoked work again.

Under a hosting panel, follow [Restoring under a hosting panel](#restoring-under-a-hosting-panel) instead.

1. **Get Penny**, in the version that made the backup or a newer one. The newest always works, because Penny brings older data up to date
   when it starts. One that is older than the backup may refuse to start.

   - **On a new server**, install Docker with Compose, and get Penny's repository:

     ```sh
     git clone ADDRESS_OF_THE_REPOSITORY penny
     cd penny
     ```

     Put your saved `.env` into this folder, and your logo into `brand`. If the `.env` is lost, make a new one as described under "First
     run" in the `README.md`. `POSTGRES_PASSWORD` may be another one than before. Then keep other accounts on the server from
     reading the database password in the file:

     ```sh
     chmod 600 .env
     ```

   - **Where Penny is installed already**, go to its folder, and leave `POSTGRES_PASSWORD` as it is: the database there knows only this one.

   All further commands are for this folder.
2. **Put the backup into place**, under the name `backups/restore.dump`. Take the name of the backup that you want in place of
   `penny-20270115-013000.dump`.

   - **From this server**:

     ```sh
     cp backups/penny-20270115-013000.dump backups/restore.dump
     ```

   - **From the other machine**: a new server first needs a key that is allowed there, so follow steps 2 to 4 of
     [A copy on another machine](#a-copy-on-another-machine). If the old server is lost, also delete its line from
     `/home/penny-backup/.ssh/authorized_keys` there. Then see which backups there are, and get one:

     ```sh
     ssh penny-backup@backup.example.com ls penny
     mkdir -p -m 700 backups
     scp penny-backup@backup.example.com:penny/penny-20270115-013000.dump backups/restore.dump
     ```

3. **Only where Penny is installed already**: make a backup of what is there now, in case you need it after all. If the database is not
   running, start it first with `docker compose up -d --wait postgres`.

   ```sh
   sh scripts/backup.sh
   ```

4. **Build Penny, start the database, and check the backup.** On a new server, the first line takes some minutes.

   ```sh
   docker compose build --pull
   docker compose up -d --wait postgres
   docker compose exec -T postgres pg_restore -f /dev/null < backups/restore.dump
   ```

   The last line reads the backup to its end, and shows nothing if it is whole. If it shows an error, repeat step 2 or take another
   backup. Nothing has changed so far.
5. **Stop the app.** From now until step 8, links do not work. On a new server, there is nothing to stop yet, and the command does no harm.

   ```sh
   docker compose stop app
   ```

6. **The next two commands delete everything in this Penny's database: all links, clicks and users. This cannot be undone.** Check with
   `pwd` that you are in the folder of the right Penny. Then empty the database:

   ```sh
   docker compose exec postgres dropdb -U penny penny
   docker compose exec postgres createdb -U penny penny
   ```

   Both show nothing if they worked. If the first one says that the database is being accessed by other users, something still uses it:
   repeat step 5, close any `psql`, and enter both commands again.
7. **Restore the backup**:

   ```sh
   docker compose exec -T postgres pg_restore -U penny -d penny --exit-on-error --single-transaction < backups/restore.dump
   ```

   It shows nothing if it worked. If it shows an error, nothing was restored: the database is still empty, and the backup is
   unharmed. Correct the cause, such as a full disk, or put another backup into place as in step 2. Then repeat from step 6.
8. **Start everything**:

   ```sh
   docker compose up -d --wait
   ```

9. **On a new server**, set up HTTPS as for a first installation, see [Which setup is yours?](#which-setup-is-yours), and let the domain
   point to the new server.
10. **Check that it worked**:

    - Open your domain and log in, with the password from the time of the backup. Penny does not ask for a setup token, because the admin
      came with the backup. If it does ask for one, the database is empty: repeat from step 5. If it asks again, the backup was made from
      an empty Penny, so repeat from step 2 with another one.
    - Open a short link that you know.
    - Count what is there. The figures must be the same as when you [tried this backup](#trying-a-backup), except for clicks that came in
      since the restore:

      ```sh
      docker compose exec postgres psql -U penny -d penny -c "SELECT (SELECT count(*) FROM links) AS links, (SELECT count(*) FROM clicks) AS clicks, (SELECT count(*) FROM users) AS users, (SELECT count(*) FROM api_keys) AS api_keys"
      ```

      `links` includes deleted ones, whose short addresses stay taken.
11. **Tidy up**: delete the file from step 2. On a new server, also set up the [backup for every night](#every-night) again.

    ```sh
    rm backups/restore.dump
    ```

If something was printed after the backup was made, create its links again at once, with the same short addresses, before someone else
takes them.

### Restoring under a hosting panel

1. On a new server, first set up Penny as described in [Hosting panels](#hosting-panels) and deploy it, with your saved settings and logo.
   Do not create an account. The version must be the one that made the backup, or a newer one.
2. On the server, become root with `sudo -i`, and enter `mkdir -p /srv/penny-backup`. Put the backup there, as in step 2 above, but with
   `/srv/penny-backup/restore.dump` in place of `backups/restore.dump`. The backups of this server are in `/srv/penny-backup/backups`. If
   Penny was in use here, also make a backup of what is there now, as in [Backups under a hosting panel](#backups-under-a-hosting-panel).
3. Find the names of both containers with `docker ps`, and check the backup. This shows nothing if the backup is whole, and changes nothing:

   ```sh
   docker exec -i NAME_OF_THE_DATABASE_CONTAINER pg_restore -f /dev/null < /srv/penny-backup/restore.dump
   ```

4. Stop the app. From now until step 7, links do not work.

   ```sh
   docker stop NAME_OF_THE_APP_CONTAINER
   ```

5. **The next two commands delete everything in this Penny's database: all links, clicks and users. This cannot be undone.** Check that it
   is the database container of the right Penny. Then empty the database:

   ```sh
   docker exec NAME_OF_THE_DATABASE_CONTAINER dropdb -U penny penny
   docker exec NAME_OF_THE_DATABASE_CONTAINER createdb -U penny penny
   ```

   Both show nothing if they worked. If the first one says that the database is being accessed by other users, the panel may have started
   the app again: repeat from step 4.
6. Restore the backup. It shows nothing if it worked. After an error, the database is empty and the backup unharmed: correct the cause, and
   repeat from step 5.

   ```sh
   docker exec -i NAME_OF_THE_DATABASE_CONTAINER pg_restore -U penny -d penny --exit-on-error --single-transaction < /srv/penny-backup/restore.dump
   ```

7. Start the app:

   ```sh
   docker start NAME_OF_THE_APP_CONTAINER
   ```

8. Check that it worked as in step 10 above, with `docker exec NAME_OF_THE_DATABASE_CONTAINER` in place of
   `docker compose exec postgres`. Then delete `/srv/penny-backup/restore.dump`.

## Trying a backup

A backup that nobody ever restored is only a hope. So try one every few months, and after each update of Penny. This happens in a
database of its own without a network, so the running Penny is not affected. It works on Penny's server and on any other computer with
Docker, and needs about as much free disk space as Penny's database.

1. Start an empty database, and wait until it is ready:

   ```sh
   docker run -d --name penny-try --network none -e POSTGRES_USER=penny -e POSTGRES_PASSWORD=only-for-trying postgres:18-alpine
   until docker exec penny-try pg_isready -q -h 127.0.0.1 -U penny; do sleep 1; done
   ```

   If this takes longer than a minute, stop it with Ctrl+C, and see with `docker logs penny-try` what is wrong.
2. Restore the backup into it, with its path in place of `backups/penny-20270115-013000.dump`. Best take one from the other machine. It
   shows nothing if it worked:

   ```sh
   docker exec -i penny-try pg_restore -U penny -d penny --exit-on-error --single-transaction < backups/penny-20270115-013000.dump
   ```

3. Count what is there:

   ```sh
   docker exec penny-try psql -U penny -d penny -c "SELECT (SELECT count(*) FROM links) AS links, (SELECT count(*) FROM clicks) AS clicks, (SELECT count(*) FROM users) AS users, (SELECT count(*) FROM api_keys) AS api_keys"
   ```

   Compare this with the same count in the running Penny, which the command in step 10 of [Restoring](#restoring) shows. The running one may
   have a little more, from the time since the backup.
4. Remove the trial database with its data:

   ```sh
   docker rm -f -v penny-try
   ```

## Deleting old clicks

Penny keeps clicks until you delete them. Deleting cannot be undone, so back up the database first. In Penny's folder, run this, with the
name that the script shows in the second line:

```sh
sh scripts/backup.sh
mv backups/penny-20270115-093000.dump backups/penny-before-cleanup.dump
```

Under its new name, the script does not delete it. [Keep it private](#keep-backups-private), and delete it when you no longer need it.
Then delete the old clicks, here those older than 12 months:

```sh
docker compose exec postgres psql -U penny -d penny -c "DELETE FROM clicks WHERE ts < now() - interval '12 months'"
```

The figures and CSV files no longer hold these clicks. The total in the "Clicks" column of the list stays as it is.

Under a hosting panel, make the backup as in [Backups under a hosting panel](#backups-under-a-hosting-panel), and start the last command
with `docker exec NAME_OF_THE_DATABASE_CONTAINER` in place of `docker compose exec postgres`.

## Check that it works

1. Open your domain and log in.
2. Look for a warning about a forwarding header:

   ```sh
   docker compose logs app | grep WARN
   ```

   If there is one, `TRUSTED_PROXIES` does not include the address your proxy connects from, or the header has another name.

Of each container's log, Docker keeps at most three files of 10 MB, as `compose.yaml` sets it.

## Updating

Each version of Penny has a tag in its repository, such as `v1.0.0`. An update gets the code of a tag, builds it and starts it.
Read all of the steps before you begin. All commands are for Penny's folder. Under a hosting panel, follow
[Updating under a hosting panel](#updating-under-a-hosting-panel) instead.

1. **See which versions exist**:

   ```sh
   git fetch --tags
   git tag
   ```

2. **Read what changes**: the file `CHANGELOG.md` of the new version, from the version that you run up to the new one. Here, and in
   step 6, put the version that you want in place of `v1.0.0`:

   ```sh
   git show v1.0.0:CHANGELOG.md
   ```

3. **Make a backup**, and give it a name of its own, here with the name that the script showed. Under this name, the script does not
   delete it. If you have set up [a copy on another machine](#a-copy-on-another-machine), use the command from its step 5 in place
   of the first line.

   ```sh
   sh scripts/backup.sh
   mv backups/penny-20270115-093000.dump backups/penny-before-update.dump
   ```

   A version before 1.0.0 has no such script. Use these two commands instead. The second one reads the backup to its end, and shows
   nothing if it is whole:

   ```sh
   (umask 077 && mkdir -p backups && docker compose exec -T postgres pg_dump -U penny -d penny -Fc > backups/penny-before-update.dump)
   docker compose exec -T postgres pg_restore -f /dev/null < backups/penny-before-update.dump
   ```

4. **Change settings** that the new version no longer accepts, as `CHANGELOG.md` says, while the older version is still running. If
   you come from a version before 1.0.0, follow [Before updating to 1.0.0](#before-updating-to-100), all of it before step 6.
5. **Note the version that you have**, for going back:

   ```sh
   git describe --tags --always
   ```

   It shows a tag, such as `v1.0.0`, or before 1.0.0 the short name of a commit.
6. **Get the new version** by its tag. The running Penny is not changed yet.

   ```sh
   git checkout v1.0.0
   ```

   Git then says that you are in a "detached HEAD" state, which is right here. If it refuses because you changed a file of the
   repository, such as the `Caddyfile`, note what you changed, undo it with `git checkout -- Caddyfile`, with the name of your file,
   and repeat this step.
7. **Build and start it**:

   ```sh
   docker compose pull postgres
   docker compose build --pull
   docker compose up -d --wait
   ```

   The first line gets the newest corrections of Postgres 18. Penny keeps running during the first two. Links do not work for a short time while Docker replaces the containers.
8. **Check** that both containers are healthy, open a short link, log in, and [look for warnings](#check-that-it-works):

   ```sh
   docker compose ps
   ```

   If Penny does not start, `docker compose logs app` says why.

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

**3. If `PUBLISH_ADDR` is a port alone**, such as `8081`, Penny is open to every network. Write `127.0.0.1:8081`, with your port,
and run `docker compose up -d`, or deploy again in your hosting panel. An address that you chose on purpose, as under
[CDN alone](#cdn-alone), stays.

**4. Keep other accounts from reading `.env`**, which holds the database password:

```sh
chmod 600 .env
```

### Going back

A newer version may change the database, and an older one cannot undo that. So going back means getting the older version and
restoring the backup that you made before the update. Everything since that backup is lost, as under [Restoring](#restoring).

The older version brings its own, older copy of this guide, so keep the newer one open, for example in your browser.

1. Make a backup of what is there now, in case you need it after all:

   ```sh
   sh scripts/backup.sh
   ```

2. Get the older version, with the tag or commit that you noted in step 5 in place of `THE_OLDER_VERSION`:

   ```sh
   git checkout THE_OLDER_VERSION
   ```

3. Follow [Restoring](#restoring) with `backups/penny-before-update.dump` as the backup, and leave out its step 3. Its step 4 builds
   the older version.

Settings that you changed for 1.0.0 can stay: the older version understands them. Your own reverse proxy can stay too.

### Updating under a hosting panel

The panel gets the code and builds it, so you choose the version there.

1. Make a backup as in [Backups under a hosting panel](#backups-under-a-hosting-panel), and rename it to
   `/srv/penny-backup/backups/penny-before-update.dump`. Before your first update to 1.0.0, the server has no script yet: copy
   `scripts/backup.sh` of 1.0.0 there, as its step 1 says.
2. Read `CHANGELOG.md` of the new version, and change the settings that it names while the panel still runs the older version.
   If the panel deploys by itself when its branch changes, do this before the branch changes.
3. Note which commit the panel deployed last, for going back.
4. In the panel, choose the tag of the new version. If it can only follow a branch, bring that branch to this version. Then deploy.
   If the build stops because `go.mod` needs a newer Go, run `docker pull golang:1.27-alpine` on the server, and deploy again.
5. Open a short link, log in, and look at the log of `app` for warnings.

To go back, choose the older commit or tag in the panel, deploy, and follow
[Restoring under a hosting panel](#restoring-under-a-hosting-panel) with `penny-before-update.dump` as the backup.
