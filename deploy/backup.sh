#!/bin/sh
# Daily backup of the database and uploaded files. Run from cron, e.g.:
#   30 2 * * * /opt/markaz/deploy/backup.sh >> /var/log/markaz-backup.log 2>&1
# The database dump holds every center's WhatsApp session keys and the
# files hold students' ID documents: keep backups private, and copy them
# off this server too (see docs/deploy.md).
set -eu

cd "$(dirname "$0")"
DEST=${BACKUP_DIR:-/var/backups/markaz}
KEEP_DAYS=${KEEP_DAYS:-14}
stamp=$(date +%Y%m%d-%H%M)

umask 077
mkdir -p "$DEST"

docker compose -f compose.prod.yml exec -T postgres \
	pg_dump -U markaz --format=custom markaz > "$DEST/db-$stamp.dump.tmp"
mv "$DEST/db-$stamp.dump.tmp" "$DEST/db-$stamp.dump"

# The app image has no shell, so a throwaway container reads its volume.
app=$(docker compose -f compose.prod.yml ps -q markaz)
docker run --rm --volumes-from "$app" alpine:3 tar czf - -C /data files > "$DEST/files-$stamp.tgz.tmp"
mv "$DEST/files-$stamp.tgz.tmp" "$DEST/files-$stamp.tgz"

find "$DEST" -name 'db-*.dump' -mtime +"$KEEP_DAYS" -delete
find "$DEST" -name 'files-*.tgz' -mtime +"$KEEP_DAYS" -delete
echo "$(date -Iseconds) backup ok: $DEST/db-$stamp.dump, $DEST/files-$stamp.tgz"
