# PUL — Portable Utility Layer

PUL is a CLI-first, cloud-agnostic integration runtime for AI apps and agents. Apps call PUL operations instead of embedding connector code for GitHub, Jira, Gmail, REST, Slack, or ServiceNow.

North star: **no app talks directly to external tools; every app goes through PUL for auth, policy, approval, execution, and receipts.**

## Governed banking sandbox release candidate

See [the read-only AGS + PUL + Revolut release runbook](docs/governed-banking-release.md) for the validated full application flow, release evidence artifact, demonstration and limitations. This is an isolated sandbox candidate, not a payment or production deployment.

## Current build status

This package is a production-grade v1 increment, not the finished GA product. It includes:

- Go single-binary CLI/runtime
- Local JSON state store suitable for local mode and test mode
- HTTP API
- App-token authentication for execution
- App registry
- Connector and operation registry
- Deny-by-default policy engine
- Approval queue
- Audit receipts for success, failure, denial, pending approval, approval execution, and rejection
- Idempotency key support
- Live-capable connectors using environment credentials, with safe dry-run fallback when credentials are absent
- Dockerfile and Docker Compose
- Tests for policy, execution, approvals, and receipt handling

## Install / run locally

```bash
go test ./...
go build -o bin/pul ./cmd/pul
./bin/pul init
./bin/pul start
```

In another terminal:

```bash
export PUL_URL=http://localhost:8080
./bin/pul status
./bin/pul app register acos
# Copy the returned one-time token, then:
export PUL_APP_TOKEN=pul_your_returned_token
./bin/pul operation list
./bin/pul app allow app_acos repo.github.search_code
./bin/pul run repo.github.search_code --app app_acos --input '{"query":"pul language:go"}'
./bin/pul receipts list
```

## Approval flow example

```bash
./bin/pul app allow app_acos ticket.jira.create
./bin/pul run ticket.jira.create --app app_acos --input '{"project":"ACOS","summary":"Checkout incident","issueType":"Task"}'
./bin/pul approvals list
./bin/pul approve <approval-id>
./bin/pul receipt show <receipt-id>
```

Write operations require approval by default. Approving the request executes the pending operation and updates the original receipt.

## Operation catalogue

### GitHub
- `repo.github.search_code`
- `repo.github.create_issue`
- `repo.github.comment_issue`

### Jira
- `ticket.jira.search`
- `ticket.jira.create`
- `ticket.jira.transition`

### Gmail
- `email.gmail.search`
- `email.gmail.read`
- `email.gmail.draft`

### REST
- `api.rest.get`
- `api.rest.post`

### Slack
- `chat.slack.post_message`
- `chat.slack.create_channel`

### ServiceNow
- `ticket.servicenow.search`
- `ticket.servicenow.create`
- `ticket.servicenow.update`
- `incident.servicenow.create`
- `incident.servicenow.update`

## Live connector credentials

If credentials are absent, connectors return safe `dry_run` outputs. Set these env vars for live calls:

```bash
# GitHub
export PUL_GITHUB_TOKEN=...

# Slack
export PUL_SLACK_TOKEN=xoxb-...

# Jira Cloud
export PUL_JIRA_BASE_URL=https://your-domain.atlassian.net
export PUL_JIRA_EMAIL=you@example.com
export PUL_JIRA_TOKEN=...

# ServiceNow
export PUL_SERVICENOW_BASE_URL=https://your-instance.service-now.com
export PUL_SERVICENOW_USER=...
export PUL_SERVICENOW_PASSWORD=...

# Gmail access token, OAuth helper still planned
export PUL_GMAIL_TOKEN=...
```

## API

```http
GET  /health
POST /v1/apps
GET  /v1/apps
POST /v1/apps/{id}/allow/{operation}
POST /v1/apps/{id}/deny/{operation}
POST /v1/apps/{id}/approval-required/{operation}
GET  /v1/connectors
GET  /v1/connectors/{provider}
GET  /v1/operations
GET  /v1/operations/{operation}
POST /v1/execute
GET  /v1/approvals
POST /v1/approvals/{id}/approve
POST /v1/approvals/{id}/reject
GET  /v1/receipts
GET  /v1/receipts/{id}
```

## Why use PUL over ACI?

ACI is broader and more mature as an integration catalogue. PUL is narrower: a CLI-first, cloud-agnostic execution runtime for your app ecosystem where app identity, approvals, and receipts are mandatory. See `docs/WHY_PUL_OVER_ACI.md`.

## V1 GA gaps still remaining

- SQLite/Postgres store adapters instead of local JSON state
- encrypted local secrets store
- proper OAuth helper for Gmail
- MCP bridge implementation
- minimal admin UI
- OpenTelemetry traces
- connector contract test harness
- backup/restore and upgrade tests
- onboarding ACOS, GovAgn, and EAPulse against this runtime


## External catalog import

PUL can inspect existing app/function catalog files and convert them into PUL-owned provider manifests without carrying over source-specific naming.

```bash
pul catalog import --app-file ./apps/slack/app.json --functions-file ./apps/slack/functions.json
```

See `docs/EXTERNAL_CATALOG_IMPORT.md`.


## Integration packs

PUL can now import broad external app/function catalogues into PUL-native integration packs.

```bash
pul catalog import-dir --source ./external-apps --out ./pul-integrations
pul pack validate --dir ./pul-integrations
pul pack docs --dir ./pul-integrations --out ./docs/integration-packs
PUL_PACKS_DIR=./pul-integrations pul start
```

Imported operations are normalised to PUL names and still pass through app auth, policy, approvals, and receipts.

See `docs/INTEGRATION_PACKS.md`.

## GA Slice 2 additions

This build includes the second GA hardening slice: optional SQL repositories with embedded migrations, Alembic migration assets, encrypted local secrets, GitHub connector hardening, transactional approval/receipt helpers, connector credential CLI, minimal MCP bridge, and a minimal admin shell.

See `docs/GA_SLICE2.md`.

## December recovery increment

See [recovery notes](docs/RECOVERY-2026-12-09.md) for security changes, new public-data operations and remaining pilot gates.
