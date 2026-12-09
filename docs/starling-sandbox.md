# AGS → PUL → Starling: sandbox-only read slice

AGS is the authority and initiator. PUL independently verifies an Ed25519 signature, exact raw JSON request SHA-256, issuer, audience, tenant, registered app and agent, operation, permit verdict, issuance/expiry (at most 60 seconds), and nonce equal to the idempotency key. The existing store reservation rejects repeated grants before connector execution. Only POST /v1/execute with an authenticated, token-bearing registered PUL app and signed grant can invoke Starling. Direct MCP and local approval paths cannot invoke Starling. PUL makes no callback to AGS. Use a single PUL instance and persistent state; distributed and crash recovery guarantees require further validation.

Server-side PUL configuration:
- PUL_SECRET_MODE=env
- PUL_CONNECTOR_STARLING_TOKEN: synthetic sandbox customer's read-only access token
- PUL_AGS_ED25519_PUBLIC_KEY: raw 32-byte Ed25519 public key, base64url without padding
- PUL_AGS_TENANT: exact configured AGS tenant
- PUL_AGS_BANKING_APP and PUL_AGS_BANKING_AGENT: registered IDs
- PUL_ADMIN_TOKEN: separate administrator credential

Grant the dedicated PUL app only the three banking.starling read operations. Never give app tokens, signing private keys or sandbox tokens to agents or browser clients. No payment, production banking, or general public endpoint is enabled. Test with fixtures first; live acceptance requires real AGS and sandbox configuration. See AGS counterpart PR for signing and dispatch.
