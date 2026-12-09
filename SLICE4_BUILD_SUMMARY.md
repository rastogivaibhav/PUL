# PUL v1 GA Slice 4 Build Summary

## Build scope

Implemented the next GA hardening slice after Slice 3:

- ServiceNow connector hardening
- Gmail connector hardening
- REST connector guardrails
- connector credential lifecycle wiring
- database driver distribution hooks
- ACOS/GovAgn onboarding examples
- additional tests

## Key changes

### 1. ServiceNow hardened

`connectors/servicenow` now:

- uses encrypted connector credentials through the common secret store
- supports env fallback through `PUL_CONNECTOR_SERVICENOW_*`
- has retry handling for transient failures and rate-limit style responses
- validates required input for search/create/update flows
- has dry-run fallback when credentials are missing

### 2. Gmail hardened

`connectors/gmail` now:

- uses encrypted credential binding `connector/gmail/token`
- supports env fallback through `PUL_CONNECTOR_GMAIL_TOKEN`
- has retry/error handling for transient failures
- keeps search/read/draft operations behind the same connector lifecycle
- has dry-run fallback when credentials are missing

OAuth browser UX is still pending, but the credential storage path is now consistent and encrypted.

### 3. REST connector guardrails

`connectors/rest` now:

- requires `PUL_REST_ALLOWLIST`
- blocks plain HTTP by default unless `PUL_REST_ALLOW_HTTP=true`
- blocks unsafe user-supplied headers such as `Host` and `Content-Length`
- supports optional bearer token from encrypted `connector/rest/bearer_token`
- adds retry/error handling for transient failures

This makes REST safer as a v1 escape hatch.

### 4. Credential lifecycle wiring

The runtime registry now passes the encrypted secret store into:

- GitHub
- Jira
- Gmail
- REST
- Slack
- ServiceNow

CLI credential setting works through:

```bash
pul connector auth set <provider> --token <token>
pul connector auth set servicenow --base-url <url> --user <user> --password <password>
pul connector auth set rest --bearer-token <token>
```

### 5. DB driver distribution hooks

Added tagged release hook:

```bash
go build -tags dbdrivers ./cmd/pul
```

The hook documents the intended release driver modules:

- `modernc.org/sqlite`
- `github.com/jackc/pgx/v5/stdlib`

The default build remains dependency-light for offline development.

### 6. App onboarding examples

Added real migration examples for:

- `examples/acos`
- `examples/govagn`

Together with the existing `examples/eapulse`, the repo now has onboarding examples for all v1 target apps.

## Validation

Passed:

```bash
go test ./...
go build ./cmd/pul
```

Added tests for:

- Gmail dry-run behaviour
- ServiceNow dry-run behaviour
- REST allowlist enforcement
- REST HTTP rejection by default

## Remaining GA work

Still pending before v1 GA:

1. Vendored/locked DB driver release profile
2. Gmail OAuth browser helper
3. Real ACOS/GovAgn/EAPulse code migration, not only examples
4. Full MCP protocol compatibility beyond the minimal bridge
5. Production admin UI beyond shell
6. Backup/restore and upgrade tests
7. Cross-platform release automation
