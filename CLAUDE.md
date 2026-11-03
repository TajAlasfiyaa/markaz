# Notes for working on markaz

- Product plan: https://claude.ai/artifact/RkJy9P88pHEK92tKHVQHxC (Arabic). Architecture: `docs/architecture.md`.
- UI text is Sudanese Arabic and the layout is RTL. Code, comments and commit messages are English.
- Only `internal/wa` may import whatsmeow.
- Every query on tenant data filters by `tenant_id`; handlers take it from `userFrom(ctx)`, never from the request.
- Schema changes are new files in `internal/platform/db/migrations` (goose). Never edit a migration that has shipped.
- Prices and WhatsApp sending limits are data or config, never constants in code.
- Tests: `go test ./...`; DB tests need `MARKAZ_TEST_DATABASE_URL` (see `.env.example`). Web: `npm run lint && npm run build` in `web/`.
- Go code must be `gofmt`-clean; CI checks it.
