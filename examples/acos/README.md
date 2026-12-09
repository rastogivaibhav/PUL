# ACOS PUL onboarding path

Purpose: remove direct connector code from ACOS for operational follow-up actions.

## Required PUL operations

- `ticket.jira.create`
- `repo.github.create_issue`
- `email.gmail.search`
- `chat.slack.post_message`

## Setup

```bash
pul app register ACOS
export PUL_APP_TOKEN=<token-returned-on-registration>
pul app allow app_acos email.gmail.search
pul app allow app_acos repo.github.create_issue
pul app approval-required app_acos ticket.jira.create
pul app approval-required app_acos chat.slack.post_message
```

## Example calls

```bash
pul run ticket.jira.create --app app_acos --input @examples/acos/jira-merchant-issue.json
pul run repo.github.create_issue --app app_acos --input @examples/acos/github-defect.json
pul run chat.slack.post_message --app app_acos --input @examples/acos/slack-alert.json
```
