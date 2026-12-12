# F08 provider contract harness

Fixture evidence and live evidence are separate. These tests inject an in-memory HTTP transport into the actual native connector from its own Go test package. No HTTP requests leave CI. Each operation's test checks method, fixed host, path, credentials, query encoding, write body when applicable, success and negative 401/403/429/timeout/malformed response. The test helper has no production configuration path. A test-only HTTP 200 does not certify a provider. Provider metadata remains L3 (or L1 for generic REST); no live promotion.

## Operation inventory and auth

| Provider | Operations | Auth / permission expectation | Pagination | Write semantics |
|---|---|---|---|---|
| GitHub | search_code, create_issue, comment_issue | bearer, code search and repository Issues permissions appropriate to token | explicit page (string), 10 per page | no automatic retry, no native idempotency asserted |
| Jira Cloud | search, create, transition | configured HTTPS tenant, email + API token, browse/create/transition rights | enhanced /rest/api/3/search/jql, page_token, 20 results | ADF description; expected 204 empty transition accepted; no write retry |
| Slack | auth_test, post_message, create_channel | named token, auth.test verifies identity only; chat:write or relevant conversations management rights | not applicable to these operations | no automatic retry; HTTP 200 ok:false rejected |
| Gmail | search, read, draft | named access token; search/read need read scope (metadata scope insufficient for q); draft requires compose-capable scope | page_token, 20 results | draft only, not send; no write retry |
| ServiceNow | ticket search/create/update, incident create/update | HTTPS tenant and local account credentials; instance table ACLs | offset, 20 results | no retry |
| ONS | datasets, dataset | public | offset, 10 results | read-only |
| Environment Agency | latest_readings | public | bounded latest results (20), no pagination contract | read-only |
| Companies House | profile, search | API key basic auth | offset -> start_index, 10 results | read-only |
| REST | get, post | uncredentialed; exact configured public HTTPS hosts | caller-specified URL; no implicit traversal | single attempt; standalone approval-gated POST still unavailable without named adapter |

Each page is requested explicitly, no automatic pagination or link-following. Native resource and approval checks remain F05/F06. HTTP 401/403/429 classified without raw error bodies; GitHub rate-limit headers and Slack ok:false mapped conservatively, no untrusted Retry-After sleep. Bounded read retries remain for transport/5xx only; cancellation prevents further retry, write retries disabled. Malformed native JSON rejected, REST validates declared JSON but accepts valid text; Jira transition alone accepts expected empty 204. Explicit live missing credentials return credential_missing and no provider dispatch; unspecified legacy mode remains compatible with explicit dry_run labeling. Public-data digest is raw bounded response digest. No provider-native idempotency or verified read-back guarantee for writes; PUL F03/F05 protects local dispatch.

Official contract references: https://developer.atlassian.com/cloud/jira/platform/rest/v3/api-group-issue-search/ ; https://developer.atlassian.com/cloud/jira/platform/rest/v3/api-group-issues ; https://developer.atlassian.com/cloud/jira/platform/rest/v3/ ; https://developers.google.com/workspace/gmail/api/reference/rest/v1/users.messages/list ; https://developer.ons.gov.uk/dataset/datasets/ ; https://developer-specs.company-information.service.gov.uk/companies-house-public-data-api/reference/search/search-companies ; https://developer.servicenow.com/print_page.do?category=null&identifier=c_TableAPI&module=api&release=zurich .

## Opt-in actual runtime probe

Operator explicitly registers and grants a test app with the exact read operation, provisions its named connection, and provides PUL_APP_TOKEN through protected environment, not argv. A local runtime is required. Example:
```
pul probe economics.ons.datasets --allow-live-read --app app_test
pul probe repo.github.search_code --allow-live-read --app app_test --connection github:test --input-file protected-query.json
pul probe chat.slack.auth_test --allow-live-read --app app_test --connection slack:test
```
Probe refuses non-read operations, remote runtime URL and missing opt-in or credentials. Explicit live execution routes through existing authenticated PUL API; no operator token, no bypass of governance. Emits safe receipt ID, observed UTC time, duration, normalized response digest (public-data raw digest if available); no payload. OBSERVED means runtime-reported completed/live/confirmed_success, not independent proof of environment authenticity. BLOCKED for missing authorization/config/access and nonzero exit; FAILED for unknown/failure/simulation; no automatic provider retry from probe. For Jira/ServiceNow/Companies House compatibility auth is still required; use a separately isolated test runtime, never production. Slack identity read is not channel history. To validate writes, use separately authorized disposable sandbox only, request normal approval, record provider reference digest, read-back and cleanup evidence manually. No automated write or cleanup in probe, no real credentials supplied. T02/T03 remain BLOCKED until authorized test-account and public read execution with actual evidence. Missing credentials must never be counted PASS for live certification.

## F09 preparation / dependency boundary
F09 may use the probe outcome for optional external doctor checks and measured first read. CLI currently has foreground start, health status, init, connection management, operation list/describe and receipt commands. Gaps: local-only doctor, predictable exit mapping, bounded HTTP/stdio behavior, OS binary smoke tests, safe local shutdown and explicit install path. F09 remains dependent on reviewed/merged F08 local gate; do not conflate fixture pass with the external onboarding target.
