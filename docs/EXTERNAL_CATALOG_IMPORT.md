# PUL external catalog import

PUL can inspect existing app/function catalog files and convert them into PUL-owned provider manifests.

The importer is intentionally one-way:

- source-specific brand/package names are sanitized
- provider names become lowercase PUL providers such as `github`, `slack`, `gmail`, `jira`
- functions become PUL operations in `<domain>.<provider>.<verb>` format
- risky actions are assigned approval-required defaults
- no source runtime code is embedded into PUL

## Command

```bash
pul catalog import \
  --app-file ./apps/slack/app.json \
  --functions-file ./apps/slack/functions.json
```

## Output shape

```json
{
  "provider": "slack",
  "displayName": "Slack",
  "authSchemes": ["oauth2"],
  "operations": [
    {
      "name": "chat.slack.chat_post_message",
      "domain": "chat",
      "provider": "slack",
      "verb": "chat_post_message",
      "risk": "external_write",
      "approvalDefault": "required"
    }
  ]
}
```

## Why this exists

This gives PUL a path to learn from large connector catalogs without inheriting their naming, package structure, or product identity. The imported manifest is only a planning/registration artifact; production execution still goes through PUL connectors, policy, approvals, and receipts.
