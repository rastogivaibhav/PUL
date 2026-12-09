# Governed Starling sandbox — read-only slice

This branch uses the original PUL registry and AGS Sovereign /evaluate API. No payment or production banking endpoint is implemented. The provider origin is fixed to https://api-sandbox.starlingbank.com. PUL checks its own app policy, then evaluates the exact banking operation and input through AGS over HTTPS, using a server-held operator key and a fixed configured app/agent identity. Only PERMIT and PERMIT_LOG proceed. Escalation, denial, invalid decision and transport failures block execution. Decision ID is included in the PUL receipt reason. Provider sandbox responses are labelled provider_sandbox, not production/live funds.

Configuration (server environment; never commit values):
- PUL_SECRET_MODE=env
- PUL_CONNECTOR_STARLING_TOKEN: access token from a synthetic Starling sandbox customer (read scopes only).
- PUL_AGS_URL: trusted HTTPS origin of the actual AGS control plane (no path).
- PUL_AGS_API_KEY: tenant-scoped AGS operator key.
- PUL_AGS_BANKING_APP: exact registered PUL app ID.
- PUL_AGS_BANKING_AGENT: exact registered AGS agent ID; callers must specify this agent.
- PUL_ADMIN_TOKEN: separate admin token; do not give it to the agent.

Grant the app only banking.starling.accounts, banking.starling.balance, banking.starling.transactions as appropriate. Register and activate the matching AGS agent and explicitly configure its scope and banking rules. Validate AGS tenant and deployment mode before use. Use a sandbox-only token. The provider connector validates UUIDs, date range (31 days maximum), rejects arbitrary input fields and refuses redirects.

Run go vet ./... and go test -race -count=1 ./... . Tests use fixtures, not bank calls. The independent sandbox integration must be exercised through PUL's HTTP execution endpoint with a real configured AGS deployment and sandbox credentials; do not send secrets or account data to CI logs. No signing, replay-safe payment execution, token refresh, production access or multi-tenant credential isolation claimed here. This is a read-only pre-pilot slice; do not expose it publicly.

References: https://developer-sandbox.starlingbank.com/docs and https://developer-sandbox.starlingbank.com/permissions .
