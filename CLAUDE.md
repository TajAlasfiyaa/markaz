# Notes for working on markaz

- Product plan: https://claude.ai/artifact/RkJy9P88pHEK92tKHVQHxC (Arabic). Architecture: `docs/architecture.md`.
- UI text is Sudanese Arabic and the layout is RTL. Code, comments and commit messages are English.
- Only `internal/wa` may import whatsmeow.
- Every query on tenant data filters by `tenant_id`; handlers take it from `userFrom(ctx)`, never from the request.
- Schema changes are new files in `internal/platform/db/migrations` (goose). Never edit a migration that has shipped.
- Prices and WhatsApp sending limits are data or config, never constants in code.
- Tests: `go test ./...`; DB tests need `MARKAZ_TEST_DATABASE_URL` (see `.env.example`). Web: `npm run lint && npm run build` in `web/`.
- Go code must be `gofmt`-clean; CI checks it.

## Local dev data

- The `markaz` database in the compose volume `markaz_pgdata` holds a real linked test number (device 1, tenant 1). Never drop that database, reset its schema, or run `docker compose down -v`: relinking means another QR scan and another pairing cooldown, and frequent relinks raise the ban risk. Tests make their own throwaway databases, so they never touch it.
- Dev login: `dev-owner@example.com` / `dev-password-123` (center "مركز التجربة").
- Dev platform admin: `admin@example.com` / `dev-admin-ccd072a91de4` (made with `markaz create-admin`). The bot answers only while the center has a running `auto_reply` subscription, granted from the admin panel.
- Back up the linked number's keys with `docker exec markaz-postgres-1 pg_dump -U markaz markaz > ~/.markaz/dev-backup.sql`. Keep the dump out of the repo; it holds the number's session keys.
