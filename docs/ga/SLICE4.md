# PUL GA Slice 4

## Scope

This slice closes more of the remaining GA gap after Slice 3:

- ServiceNow connector hardening
- Gmail connector hardening
- REST connector guardrails
- connector credential lifecycle wired into encrypted secret store
- DB driver distribution hooks
- ACOS and GovAgn onboarding examples

## Implemented

### ServiceNow

ServiceNow now uses the same encrypted connector credential lifecycle as GitHub, Slack and Jira:

- `connector/servicenow/base_url`
- `connector/servicenow/user`
- `connector/servicenow/password`

It now includes retries for transient failures and rate-limit style responses.

### Gmail

Gmail now uses encrypted connector credentials:

- `connector/gmail/token`

The connector supports search, read and draft creation through the same retry/error-handling pattern. OAuth browser flow is still a future UX improvement, but token storage is now consistent and encrypted.

### REST

Generic REST is now guarded by default:

- HTTPS only unless `PUL_REST_ALLOW_HTTP=true`
- host allowlist required through `PUL_REST_ALLOWLIST`
- blocked unsafe headers such as `Host` and `Content-Length`
- retries and error mapping for transient failures
- optional bearer token from `connector/rest/bearer_token`

This prevents PUL from becoming an unbounded SSRF-like execution surface.

### DB drivers

Added a tagged production driver hook:

```bash
go build -tags dbdrivers ./cmd/pul
```

The release profile should vendor/lock:

- `modernc.org/sqlite`
- `github.com/jackc/pgx/v5/stdlib`

The default offline build remains dependency-light.

### App onboarding examples

Added concrete migration examples for:

- ACOS
- GovAgn

EAPulse examples already existed from Slice 3.

## Still pending after this slice

- real vendored DB driver lockfile in release profile
- Gmail OAuth browser helper
- real app repository migration, not just onboarding examples
- fuller MCP protocol compatibility
- production admin UI beyond the shell
- backup/restore and cross-platform release automation
