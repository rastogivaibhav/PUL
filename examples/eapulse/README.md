# EAPulse → PUL onboarding example

This is the first recommended real-app onboarding path for PUL.

## Register EAPulse

```bash
pul app register EAPulse
export PUL_APP_TOKEN=<returned-token>
```

## Allow operations

```bash
pul app allow app_eapulse ticket.jira.create
pul app allow app_eapulse repo.github.create_issue
pul app allow app_eapulse chat.slack.post_message
pul app approval-required app_eapulse ticket.jira.create
pul app approval-required app_eapulse repo.github.create_issue
pul app approval-required app_eapulse chat.slack.post_message
```

## Configure credentials

```bash
pul connector auth set github --token "$GITHUB_TOKEN"
pul connector auth set slack --token "$SLACK_BOT_TOKEN"
pul connector auth set jira --base-url https://example.atlassian.net --email user@example.com --token "$JIRA_API_TOKEN"
```

## Example EAPulse calls

Create a Jira issue through PUL:

```bash
pul run ticket.jira.create --app app_eapulse --input @examples/eapulse/jira-create.json
```

Create a GitHub issue through PUL:

```bash
pul run repo.github.create_issue --app app_eapulse --input @examples/eapulse/github-issue.json
```

Post a Slack message through PUL:

```bash
pul run chat.slack.post_message --app app_eapulse --input @examples/eapulse/slack-message.json
```

The expected flow is: policy check → approval if required → connector execution → receipt.
