# Deploying markaz

One Linux server runs everything: the app (API, WhatsApp connections and
jobs in one process, see [decision 3](decisions/0003-one-process-first.md)),
Postgres, and Caddy for HTTPS. The files are in [`deploy/`](../deploy).

## What you need

- A Linux server with Docker and the compose plugin. 2 GB of RAM is plenty
  for the first centers. Its IP is the IP every center's WhatsApp number
  connects from, so keep it for the long run.
- A domain, with its DNS A record pointing at the server. Caddy needs it
  before the first start to get the certificate.
- Ports 80 and 443 open.

## First start

```sh
git clone <repo> /opt/markaz
cd /opt/markaz/deploy
cp env.prod.example .env
# edit .env: MARKAZ_DOMAIN, and POSTGRES_PASSWORD from `openssl rand -hex 24`
chmod 600 .env
docker compose -f compose.prod.yml up -d --build
```

Check it is up: `curl -s -o /dev/null -w '%{http_code}\n' https://$DOMAIN/readyz`
prints `204`.

Create your admin account. The password goes in the environment, never on
the command line:

```sh
read -s -p 'admin password: ' PW && echo
docker compose -f compose.prod.yml exec -T -e MARKAZ_ADMIN_PASSWORD="$PW" markaz /markaz create-admin you@example.com
unset PW
```

Then sign in at `https://$DOMAIN`, open **الباقات**, and add the plans and
your payment accounts before the first center signs up.

## A new center

In prod a new signup waits for activation. On the admin page: confirm the
owner's phone (alerts go there), activate the account, and grant
**الرد الآلي** for the days paid. The bot answers nobody until both are
done, and starts in **موقف**: the center turns it on from its bot page.

## Updates

```sh
cd /opt/markaz && git pull
cd deploy && docker compose -f compose.prod.yml up -d --build
```

Migrations run on start. A deploy restarts every WhatsApp connection; the
fixed `MARKAZ_INSTANCE_ID` lets the new process take its numbers back at
once. Avoid deploying many times a day: frequent reconnects look bad to
WhatsApp.

## Backups

`deploy/backup.sh` dumps the database and archives the uploaded files into
`/var/backups/markaz`, keeping 14 days. Run it daily from root's crontab:

```cron
30 2 * * * /opt/markaz/deploy/backup.sh >> /var/log/markaz-backup.log 2>&1
```

A backup on the same disk does not survive the server. Copy
`/var/backups/markaz` somewhere else every day too (another server, or
object storage with rclone). The dumps hold every center's WhatsApp session
keys and the archives hold students' ID documents: store them encrypted and
private.

### Restore

```sh
cd /opt/markaz/deploy
docker compose -f compose.prod.yml stop markaz
docker compose -f compose.prod.yml exec -T postgres \
  pg_restore -U markaz -d markaz --clean --if-exists < /var/backups/markaz/db-YYYYMMDD-HHMM.dump
app=$(docker compose -f compose.prod.yml ps -aq markaz)
docker run --rm -i --volumes-from "$app" alpine:3 sh -c 'rm -rf /data/files && tar xzf - -C /data' \
  < /var/backups/markaz/files-YYYYMMDD-HHMM.tgz
docker compose -f compose.prod.yml start markaz
```

Practice a restore on a spare machine before you need it.

## Logs

`docker compose -f compose.prod.yml logs -f markaz` shows JSON logs. A
number that disconnects shows on the admin **الأرقام** page, problems first.

## Railway (trial / quick deploy)

`railway.toml` configures the Dockerfile build and `/readyz` healthcheck.

1. Create a Railway project with a **PostgreSQL** service and a service from
   this GitHub repo. Keep replicas at **1**.
2. Generate a public domain for the `markaz` service (or attach your custom
   domain).
3. Attach a **Volume** mounted at `/data` so uploaded receipts and ID
   documents persist across deploys.
4. Set these variables on the `markaz` service:
   - `DATABASE_URL=${{Postgres.DATABASE_URL}}`
   - `MARKAZ_AUTO_MIGRATE=true`
   - `MARKAZ_INSTANCE_ID=markaz-1`
   - `RAILWAY_RUN_UID=0` (required so the container can write to the `/data` volume)
   - `MARKAZ_PUBLIC_URL=https://${{RAILWAY_PUBLIC_DOMAIN}}` (optional if using the generated Railway domain; required if using a custom domain)
   - For the first deploy only: `MARKAZ_BOOTSTRAP_ADMIN_EMAIL` and `MARKAZ_BOOTSTRAP_ADMIN_PASSWORD` (at least 12 characters). Remove them after signing in.

Note: Railway's default outbound IP is not a dedicated static IP, and every
redeploy reconnects all WhatsApp numbers. Fine for a trial; move to a single
VPS with a fixed IP once real centers depend on it.
