# PUL v1 to v2 build plan

## V1 release scope

Apps: ACOS, GovAgn, EAPulse/EAPulae.

Connectors: GitHub, Jira, Gmail, REST, Slack, ServiceNow.

V1 is done only when the three apps call PUL for their selected connector operations and every execution path produces an audit receipt.

## V1 phases

1. Runtime hardening
   - replace local JSON state with SQLite local mode and Postgres server mode
   - add migrations
   - add request auth and app tokens
   - add idempotency and correlation guarantees

2. CLI production UX
   - keep CLI first
   - add config profiles for local/team/server
   - support `--input @file.json`
   - add connector credential setup commands

3. Live connectors
   - GitHub
   - Slack
   - Jira
   - ServiceNow
   - Gmail OAuth helper
   - REST allowlist and redaction

4. Security baseline
   - encrypted local secrets
   - no secret logging
   - explicit app permissions
   - write approval by default
   - redaction rules for receipt summaries

5. MCP bridge
   - expose operation catalogue as MCP tools
   - route every MCP tool call through normal policy and receipt path

6. Admin UI
   - apps
   - connectors
   - operations
   - approvals
   - receipts

7. App onboarding
   - ACOS: Jira/GitHub/Gmail/Slack
   - GovAgn: ServiceNow/Gmail/REST with approvals
   - EAPulse: Jira/GitHub/ServiceNow/Slack

8. GA hardening
   - connector contract tests
   - negative security tests
   - Docker install test
   - backup/restore
   - upgrade test
   - release notes

## V2 scope

V2 turns PUL into ecosystem-grade capability fabric.

Add:
- OpsIntel consumer
- AgentKraft integration
- optional LLM-Kosh receipt export
- Google Drive
- Calendar
- Confluence
- SharePoint
- Postgres connector
- PagerDuty
- capability aliases like `ticket.create -> ticket.jira.create`
- multi-tenant mode
- RBAC
- OIDC/SSO
- Vault/KMS adapters
- OpenTelemetry traces
- Helm chart
- audit export
