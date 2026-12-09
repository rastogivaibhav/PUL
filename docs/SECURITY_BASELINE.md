# PUL Security Baseline

## Current implemented controls

- App registration issues a one-time app token and rejects duplicate application IDs.
- App tokens are stored as SHA-256 hashes, never as plaintext.
- `/v1/execute` requires a valid app token for apps that have a token hash.
- `PUL_APP_TOKEN` is supported by the CLI for authenticated execution.
- Deny-by-default policy remains enforced after authentication.
- Every authentication failure creates a receipt.
- Every policy denial creates a receipt.
- Write/external/destructive/admin operations require approval by default.
- Approval execution updates the original receipt.
- Idempotency is scoped by application and request fingerprint (operation plus canonical input hash).
- Concurrent duplicate requests reserve a single execution and return the same receipt reference.
- REST and MCP calls share the same idempotency enforcement.
- Receipt and approval listings are app-scoped; unscoped operator access requires `PUL_ADMIN_TOKEN`.
- Individual receipts require the owning app identity or the operator token.
- Operator APIs are closed by default when `PUL_ADMIN_TOKEN` is not configured.
- Connector credentials are read from environment variables and are not written to state.

## Local development escape hatch

`PUL_AUTH_DISABLED=true` disables app-token enforcement for local-only development. Do not use it in team or production mode.

## Remaining GA security work

- Encrypted local secret store.
- SecretStore interface with env, file, Vault, cloud KMS adapters.
- OIDC/service identity as an alternative to the implemented admin token.
- Request body size limits.
- Per-app rate limiting.
- Redaction rules for receipt summaries and approval payloads.
- Signed receipts.
- API audit export.
