# GovAgn PUL onboarding path

Purpose: prove governance-style execution with approvals and receipts.

## Required operations

- `ticket.servicenow.create`
- `ticket.servicenow.update`
- `email.gmail.search`
- `api.rest.post`

## Setup

```bash
pul app register GovAgn
export PUL_APP_TOKEN=<token-returned-on-registration>
pul app allow app_govagn email.gmail.search
pul app approval-required app_govagn ticket.servicenow.create
pul app approval-required app_govagn api.rest.post
```

## Example calls

```bash
pul run ticket.servicenow.create --app app_govagn --input @examples/govagn/servicenow-ticket.json
PUL_REST_ALLOWLIST=governance.internal pul run api.rest.post --app app_govagn --input @examples/govagn/rest-policy-event.json
```
