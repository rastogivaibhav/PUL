# PUL v1 GA Slice 3 build summary

## Implemented

- SQL storage bootstrap now supports `PUL_STORE=auto|sql|file`.
- Local runtime can attempt SQL mode using `PUL_DB_DRIVER`/`PUL_DB_DSN` and safely fall back to file mode in offline/non-driver builds.
- Added DB driver distribution documentation for SQLite and Postgres release profiles.
- Added embedded migration smoke test and retained Alembic migration option.
- Slack connector hardened with encrypted secret lookup, retries, timeouts, API error mapping and health checks.
- Jira connector hardened with encrypted secret lookup, retries, timeouts, API error mapping and health checks.
- Connector credential CLI now supports multiple secret fields per provider.
- MCP calls now go through the same app-token authorization path as `/v1/execute`.
- Approval execution updates approval status to `executed` or `failed_after_approval` after execution.
- Admin UI upgraded from static links to a minimal operator console with runtime views and approve/reject actions.
- Added EAPulse onboarding example with Jira/GitHub/Slack sample payloads.

## Validation

- `go test ./...` passes.
- `go build ./cmd/pul` passes.
- Runtime `/health`, `/mcp/tools`, and `/admin` smoke-tested.
- CLI app registration + authenticated dry-run operation smoke-tested.

## Remaining for GA

- Add and lock actual SQLite/Postgres Go driver dependencies in the final distribution build.
- Make SQL mode mandatory/default in release builds after drivers are vendored/locked.
- Finish live connector contract tests for Slack/Jira using HTTP test servers.
- Harden ServiceNow, Gmail OAuth and REST allowlist guardrails.
- Complete real ACOS/GovAgn/EAPulse code migrations.
