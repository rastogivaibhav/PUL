# PUL GA Slice 2: DB, Secrets, GitHub, MCP, Admin

This increment closes the next GA gaps without changing PUL's product boundary.

## Added

- SQL repository implementation under `internal/sqlstore` using `database/sql`.
- Embedded SQL migrations under `internal/sqlstore/migrations`.
- Alembic migration option under `migrations/alembic` for teams that prefer Python-managed schema rollout.
- Plain SQL migration copy under `migrations/sql`.
- Encrypted local secret store under `internal/secret` using AES-GCM.
- Connector credential lifecycle via `pul connector auth set <provider> --token <token>`.
- GitHub connector credential lookup from encrypted secret store or env-backed secret store.
- GitHub retry handling for transient 5xx/429 responses.
- GitHub rate-limit error mapping.
- GitHub mocked live-path tests.
- Transactional approval + receipt helper usage for approval-required and rejection flows.
- Minimal MCP bridge:
  - `GET /mcp/tools`
  - `POST /mcp/call`
- Minimal admin shell at `GET /admin`.

## DB modes

Default mode remains local file-backed for dependency-free single-binary use.

SQL mode is enabled by setting:

```bash
PUL_DB_DRIVER=sqlite     # or postgres, if the binary is built with that driver registered
PUL_DB_DSN=pul.db        # driver-specific DSN
```

The current repository is intentionally `database/sql` based and does not hardcode a cloud provider. To keep the default binary dependency-light, SQL drivers are expected to be linked by the distribution profile that needs them.

## Alembic option

For teams that already standardise on Alembic:

```bash
cd migrations/alembic
alembic upgrade head
```

Use `sqlalchemy.url` in `alembic.ini` or override it in CI/CD.

## Secret storage

Default encrypted file store:

```bash
~/.pul/secrets.json
~/.pul/secret.key
```

Set a stable key explicitly with:

```bash
export PUL_SECRET_KEY=<base64-32-byte-key-or-passphrase>
```

Set GitHub token:

```bash
pul connector auth set github --token ghp_xxx
```

Env-backed fallback:

```bash
export PUL_CONNECTOR_GITHUB_TOKEN=ghp_xxx
```

## MCP usage

List tools:

```bash
curl http://localhost:8080/mcp/tools
```

Call a tool:

```bash
curl -X POST http://localhost:8080/mcp/call \
  -H 'content-type: application/json' \
  -d '{"tool":"repo_github_search_code","caller":{"app":"app_acos"},"input":{"query":"pul"}}'
```

MCP calls still route through the same operation execution path, policy, approval and receipts.

## Remaining GA gaps

- Ship concrete distribution profiles with bundled SQLite/Postgres drivers.
- Complete admin UI beyond the current shell.
- Harden Slack, Jira, ServiceNow, Gmail and REST to GitHub's new standard.
- Add operator authentication for admin endpoints.
- Add real ACOS/GovAgn/EAPulse migrations.
