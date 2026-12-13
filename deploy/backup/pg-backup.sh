#!/usr/bin/env sh
# Nightly Postgres backup for the Compose stack (audit J-13).
#
#   deploy/backup/pg-backup.sh backup   dump, encrypt, check, prune
#   deploy/backup/pg-backup.sh verify FILE
#                                       restore FILE into a scratch database
#                                       inside the postgres container, count
#                                       the migrations, then drop it
#
# The dump holds health data. It is written only encrypted, with `age` to the
# public key in AGE_RECIPIENT; the private key never lives on this host. Text
# fields are also v1: AES-GCM ciphertext, so a restore needs the same
# DATA_ENCRYPTION_KEY: keep that key in the secret store, never beside a dump.
#
# Settings (environment):
#   AGE_RECIPIENT     required: age public key (age1...) to encrypt to
#   BACKUP_DIR        where dumps go (default /var/backups/ronas); copy them
#                     off the host too, e.g. with rclone to object storage
#   RETENTION_DAYS    delete local dumps older than this (default 14)
#   COMPOSE_FILE      default deploy/docker-compose.yml
#   PGUSER, PGDATABASE  default ronas, as in the Compose file
#   AGE_IDENTITY      only for verify: the private key file to decrypt with
#
# Cron, as the deploy user, from the repository root:
#   15 3 * * * cd /srv/ronas && AGE_RECIPIENT=age1... deploy/backup/pg-backup.sh backup >>/var/log/ronas-backup.log 2>&1
set -eu

COMPOSE_FILE="${COMPOSE_FILE:-deploy/docker-compose.yml}"
BACKUP_DIR="${BACKUP_DIR:-/var/backups/ronas}"
RETENTION_DAYS="${RETENTION_DAYS:-14}"
PGUSER="${PGUSER:-ronas}"
PGDATABASE="${PGDATABASE:-ronas}"

pg() { docker compose -f "$COMPOSE_FILE" exec -T postgres "$@"; }
say() { printf '%s %s\n' "$(date -u +%Y-%m-%dT%H:%M:%SZ)" "$*"; }

backup() {
	: "${AGE_RECIPIENT:?set AGE_RECIPIENT to an age public key}"
	command -v age >/dev/null || { say "age is not installed"; exit 1; }
	umask 077
	mkdir -p "$BACKUP_DIR"
	out="$BACKUP_DIR/ronas-$(date -u +%Y%m%dT%H%M%SZ).dump.age"
	tmp="$out.partial"
	# Custom format: compressed, and pg_restore can pick tables from it.
	pg pg_dump -U "$PGUSER" -d "$PGDATABASE" --format=custom --no-owner --no-privileges |
		age -r "$AGE_RECIPIENT" -o "$tmp"
	# A dump that is empty or cut short is not a backup.
	size="$(wc -c <"$tmp")"
	if [ "$size" -lt 1024 ]; then
		rm -f "$tmp"
		say "backup failed: the dump is only $size bytes"
		exit 1
	fi
	mv "$tmp" "$out"
	say "backup written: $(basename "$out") ($size bytes)"
	find "$BACKUP_DIR" -name 'ronas-*.dump.age' -type f -mtime +"$RETENTION_DAYS" -print -delete |
		while read -r gone; do say "pruned $(basename "$gone")"; done
}

verify() {
	file="${1:?usage: pg-backup.sh verify FILE}"
	: "${AGE_IDENTITY:?set AGE_IDENTITY to the private key file}"
	scratch="ronas_restore_check"
	pg dropdb -U "$PGUSER" --if-exists "$scratch"
	pg createdb -U "$PGUSER" "$scratch"
	trap 'pg dropdb -U "$PGUSER" --if-exists "$scratch" >/dev/null 2>&1 || true' EXIT
	age -d -i "$AGE_IDENTITY" "$file" | pg pg_restore -U "$PGUSER" -d "$scratch" --no-owner --exit-on-error
	count="$(pg psql -U "$PGUSER" -d "$scratch" -At -c 'SELECT count(*) FROM schema_migrations')"
	say "restore check passed: $count migrations recorded in $(basename "$file")"
}

case "${1:-}" in
backup) backup ;;
verify) shift; verify "$@" ;;
*)
	echo "usage: $0 backup | verify FILE" >&2
	exit 2
	;;
esac
