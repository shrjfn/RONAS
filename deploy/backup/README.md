# Backups

`pg-backup.sh` dumps the Compose stack's Postgres, encrypts the dump with
[age](https://age-encryption.org), and prunes old local copies (audit J-13).
Read the header of the script for every setting.

## Set up once

1. Install `age` on the host. On a machine that is *not* the server, run
   `age-keygen -o ronas-backup.key`, keep that file in the team's secret
   store, and copy only the public key (`age1...`) to the server.
2. Add the cron line from the script header with `AGE_RECIPIENT` set.
3. Copy `BACKUP_DIR` off the host every night (object storage with
   versioning, in the EU). A backup that lives only beside the database it
   protects is not a backup.
4. Keep `DATA_ENCRYPTION_KEY` in the secret store too. Without it the
   encrypted columns of a restored database cannot be read; never store it
   next to the dumps.

## Check a backup (monthly, and before any risky migration)

On the server, with the private key brought over just for the check:

```sh
AGE_IDENTITY=/path/to/ronas-backup.key deploy/backup/pg-backup.sh verify /var/backups/ronas/ronas-<stamp>.dump.age
```

It restores into a scratch database inside the postgres container, counts
the recorded migrations, and drops the scratch database. Remove the private
key from the server afterwards. Write the date and result in the operations
log.

## Restore for real

Stop the API and web containers, then restore into the `ronas` database:

```sh
docker compose -f deploy/docker-compose.yml stop api web
age -d -i ronas-backup.key ronas-<stamp>.dump.age |
  docker compose -f deploy/docker-compose.yml exec -T postgres \
  pg_restore -U ronas -d ronas --clean --if-exists --no-owner --exit-on-error
docker compose -f deploy/docker-compose.yml run --rm --no-deps --entrypoint /usr/local/bin/migrate api
docker compose -f deploy/docker-compose.yml up -d
```

The migrate step brings an older dump up to the current schema.

## What this does not cover

- Point-in-time recovery: a nightly dump can lose up to a day of writes.
  WAL archiving (for example with pgBackRest) closes that gap.
- Uploaded vetting documents live in the database (`therapist_documents`),
  so they are in the dump.
- Deletion requests: an erased account stays in older dumps until they age
  out. State the retention period (`RETENTION_DAYS` plus the off-site copy's)
  in the privacy notice.
