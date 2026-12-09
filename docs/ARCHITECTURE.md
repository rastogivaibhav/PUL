# PUL Architecture

## North star

No AI app directly calls external tools. Every AI app calls PUL. PUL handles operation routing, policy, approval and receipts.

## Runtime primitives

- App: a registered caller such as ACOS, GovAgn or EAPulse.
- Operation: executable name using `<domain>.<provider>.<verb>`.
- Connector: provider adapter exposing operations.
- Policy decision: allow/deny/approval-required.
- Approval: human gate for risky operations.
- Receipt: immutable-style audit record for every execution attempt.

## V1 operations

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

## Cloud agnostic rule

PUL core must depend on interfaces, not cloud-specific services:

- SecretStore
- ReceiptStore
- EventBus
- CredentialStore
- AuditSink

Adapters can later target local file, SQLite, Postgres, Vault, AWS, Azure or GCP.
