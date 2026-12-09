# PUL GA Slice 3

This slice moves PUL closer to a runnable default production app while preserving offline builds.

## Added / hardened

- Storage bootstrap now supports `PUL_STORE=auto|sql|file`.
- SQL becomes the intended default path when a database driver is linked and a DSN/driver is provided.
- File store remains a dev fallback so the binary can still run in constrained/offline builds.
- Slack connector now uses encrypted connector credentials, retry handling, timeout handling, Slack API error mapping and health checks.
- Jira connector now uses encrypted connector credentials, retry handling, timeout handling, HTTP error mapping and health checks.
- Connector credential CLI now supports multiple provider fields, not only token:

```bash
pul connector auth set slack --token xoxb-...
pul connector auth set jira --base-url https://example.atlassian.net --email user@example.com --token ...
```

- MCP calls now use the same app-token authorization path as `/v1/execute`.
- Approval execution now updates the approval state after the approved operation completes or fails.
- Admin UI shell now supports runtime views and approval actions from the browser.
- Added EAPulse onboarding example.

## SQL / driver note

The repository layer uses `database/sql` and migration assets are present. External Go SQL drivers are intentionally not vendored in this offline scaffold. For a full distribution build, add one of these profiles:

- SQLite: `modernc.org/sqlite` or `github.com/mattn/go-sqlite3`
- Postgres: `github.com/lib/pq` or `github.com/jackc/pgx/v5/stdlib`

Then run with:

```bash
PUL_STORE=sql PUL_DB_DRIVER=sqlite PUL_DB_DSN=$HOME/.pul/pul.sqlite pul start
PUL_STORE=sql PUL_DB_DRIVER=postgres PUL_DB_DSN='postgres://pul:pul@localhost:5432/pul?sslmode=disable' pul start
```

Alembic migration files are also included for teams that want DB migrations owned by Python/Alembic instead of the embedded Go migrator.
