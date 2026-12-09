# PUL integration packs

PUL now supports a PUL-native integration-pack format so that broad external app/function catalogues can be learned as metadata without copying their product identity, package structure, or runtime assumptions.

## Why this exists

PUL should not become a clone of any existing integration marketplace. The goal is to learn the catalogue pattern and convert it into PUL-owned operations that still pass through PUL's app policy, approvals, and receipts.

## Pack shape

Each pack lives under:

```text
pul-integrations/<provider>/pul.manifest.json
```

The manifest contains:

```json
{
  "schemaVersion": "pul.integration-pack/v1",
  "provider": "github",
  "displayName": "GitHub",
  "maturity": "L1_generic_rest",
  "authSchemes": ["oauth2"],
  "operations": []
}
```

## Maturity levels

- `L0_catalog_imported`: operation is discoverable, but not live executable yet.
- `L1_generic_rest`: operation has REST method/path/server metadata and can execute through PUL's generic pack executor.
- `L2_auth_bound`: operation has validated credential binding semantics.
- `L3_typed_connector`: provider has a hand-written Go connector.
- `L4_production_certified`: connector has tests, mocks, retries, redaction, docs, and production validation.

## Commands

Import one app/function pair as a PUL pack:

```bash
pul catalog import --app-file app.json --functions-file functions.json --pack
```

Import a directory of app folders into PUL packs:

```bash
pul catalog import-dir --source ./external-apps --out ./pul-integrations
```

Validate packs:

```bash
pul pack validate --dir ./pul-integrations
```

Generate docs:

```bash
pul pack docs --dir ./pul-integrations --out ./docs/integration-packs
```

Run PUL with packs enabled:

```bash
PUL_PACKS_DIR=./pul-integrations pul start
```

## Naming rule

All imported operations are normalised to:

```text
<domain>.<provider>.<verb>
```

Examples:

```text
repo.github.get_user
ticket.jira.create_issue
chat.slack.post_message
calendar.google_calendar.create_event
```

## Safety model

Even imported operations are not directly callable by apps. They still require:

1. app registration
2. app token authentication
3. operation allow-listing
4. risk-based approval if required
5. execution receipt creation

## What was deliberately avoided

The importer does not preserve external platform naming, branding, internal package layout, or runtime structure. The output is PUL-owned integration metadata.
