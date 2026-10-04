# Corporate Workspace — Stage 2.2.1

Stage 2.2.1 is a compatible stabilization update for the SQLite-based Stage 2.1 release.
Profiles, server-side sessions, audit data and existing SQLite data survive application
restart and update.

## Quick start

```bash
go mod tidy
go fmt ./...
go run ./cmd/server
```

Open http://localhost:8080.

On the first start, the application creates `data/corporate-workspace.db`, applies
embedded migrations and, when `bootstrap.seed_demo_data` is enabled, creates demo data.

## Demo access

- `admin@alpha.example` / `demo` — access to two companies.
- `ivan@alpha.example` / `demo` — access to one company.

## Stage 2.2.1 highlights

- Embedded migration history in `schema_migrations`.
- Automatic Stage 2.1 to Stage 2.2.1 SQLite upgrade without deleting the database.
- Server-side session cleanup and configurable TTL.
- POST-only active-company switch with membership verification.
- Optimistic locking and audit records for contact changes.
- Personal email visibility respected by the directory.
- Safer login, profile and external-link handling.

## Configuration

`security.session_ttl_seconds` defaults to `28800` seconds if it is missing from an
existing configuration file. For local HTTP development keep `cookie_secure` set to
`false`; set it to `true` behind HTTPS.

`bootstrap.seed_demo_data` controls whether an empty database receives demo users.
It does not alter a database that already contains users.

## Verification

```bash
go vet ./...
go test ./...
go build ./cmd/server
```

See `UPGRADE_FROM_STAGE_2_1.md` for update and rollback steps.
