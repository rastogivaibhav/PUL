# Integrate PUL with your agent or harness

PUL is the execution boundary, not the agent's planner. It accepts authenticated, scoped operation proposals and records what happened. Use the same interface regardless of model or framework. See [AGENTS.md](../AGENTS.md) for agent-safe instructions and [README](../README.md) for release status.

## 1. Choose your interface

| Harness capability | Integration path |
| --- | --- |
| Local MCP client (IDE, coding assistant, agent host) | Native stdio |
| Remote MCP client | Separately provisioned HTTPS MCP gateway |
| Function calling / custom tool loop | REST or source SDK |
| Script or CI harness | CLI or SDK |
| Another trusted PUL runtime | Configured federation, not an arbitrary peer |

No specific third-party harness is claimed independently certified. Check the client's supported protocol and deployment requirements. Never point the agent at an operator interface.

## 2. Safe first run — no provider calls

From a trusted checkout, use Go as pinned in go.mod and Python 3.10+.

```sh
go mod verify
go build -o pul-preview ./cmd/pul
python -B tests/cli/f09_smoke.py ./pul-preview --sdk
```

Use pul-preview.exe in both commands on Windows. The existing automated smoke test creates temporary state and an app, verifies default denial and receipt retrieval, then cleans up. This is a real local runtime exercise with zero provider calls. Public binary and SDK package distribution is pending; do not invent installation URLs.

## 3. Operator setup for a persistent application

These Bash commands assume an operator-approved trusted pul binary on PATH, a fresh disposable account and private working directory. The runtime persists state in the user's profile. Never reuse an existing production profile for this tutorial. Follow [the maintained manual example](../examples/acos/README.md) for lifecycle and token handling.

Operator terminal:

```sh
umask 077
pul init --operator-token-file "$PWD/operator.token"
PUL_ADMIN_TOKEN_FILE="$PWD/operator.token" pul start 127.0.0.1:8080
```

Separate operator shell, same directory:

```sh
export PUL_URL=http://127.0.0.1:8080
export PUL_ADMIN_TOKEN_FILE="$PWD/operator.token"
pul app register harness --token-file "$PWD/harness.token"
```

No operation grants yet. The app's token file is the only credential supplied to the app process. Before enabling a particular operation, the operator must configure the grant and any required verified named connection. For a future authorised GitHub write, the existing CLI supports:

```sh
pul app grant app_harness repo.github.create_issue --approval-required
```

Without a verified named connection, this write must be blocked before approval. Do not grant this operation unless the user actually needs it. [Connections](PUL_NEXT_F04_CONNECTIONS.md) describes protected-stdin and OAuth onboarding. An operator can stop the local runtime with pul stop.

## 4. Local MCP: wire the actual native server

Use an absolute binary and token-file path. Launch in a **clean environment** with only required OS variables. On Unix a wrapper can use:

```sh
exec env -i HOME="$HOME" PATH="/usr/bin:/bin" /absolute/path/pul mcp serve --app app_harness --token-file /private/path/harness.token --runtime http://127.0.0.1:8080
```

Illustrative client configuration (adapt to the host's schema; not automatic installation):

```json
{
  "mcpServers": {
    "pul": {
      "command": "/absolute/path/clean-pul-launcher",
      "args": []
    }
  }
}
```

On Windows use a clean process launcher with required variables such as SystemRoot, TEMP and TMP. The launcher should pass the same documented PUL arguments. The server rejects recognizable ambient credential variables. Do not put tokens directly in JSON or argv. Use tools/list to discover actual scoped tools; call only those returned. A discovered tool may still require a named connection, resource-specific grant or operator approval. For native result projections, launch constraints and protocol support, see [F12](PUL_NEXT_F12_NATIVE_MCP.md).

Remote MCP requires a separately deployed TLS gateway and scoped client credential, not the loopback backend exposed to the internet. The operator guide [F18](PUL_NEXT_F18_REMOTE_MCP.md) includes actual command arguments, HTTPS endpoint shape and optional external OAuth protected-resource configuration.

## 5. Direct REST: minimal function/tool adapter

The authoritative shape is [OpenAPI v1](../api/openapi.v1.json). Use a numeric loopback endpoint, direct transport, no redirects, bounded timeouts and app-scoped bearer authentication. The header X-PUL-App must identify the same app as the credential. Never use an operator token.

Example HTTP request shape for an **ungranted** public-data operation in the fresh tutorial app:

```http
POST /v1/execute HTTP/1.1
Host: 127.0.0.1:8080
Authorization: Bearer [read scoped token from protected storage at runtime]
X-PUL-App: app_harness
Content-Type: application/json

{"operation":"economics.ons.datasets","input":{},"mode":"live","idempotencyKey":"offline-first-proposal"}
```

Expected outcome: denied, with providerEffect=not_attempted. Do not grant it just to turn this test into success. If the app was previously granted this operation, this is **not** a guaranteed offline example; use the isolated smoke test instead.

Other API routes: GET /v1/search?q=...; GET /v1/operations; GET /v1/executions/{id}; GET /v1/receipts/{id}; POST /v1/executions/{id}/cancel. See the contract for pagination and response status. Preserve receiptId, approvalId and providerEffect; do not infer success from HTTP status alone.

## 6. Python SDK: source-based, no registry install

Run from the checkout root with an existing disposable tutorial app and its private token file. Set PUL_HARNESS_TOKEN_FILE to the absolute file path in the application shell. Do not inherit the operator token or provider credentials.

```python
import os
import sys
from pathlib import Path

sys.path.insert(0, str(Path("sdk/python").resolve()))
from pul_client import Client

token = Path(os.environ["PUL_HARNESS_TOKEN_FILE"]).read_text().strip()
client = Client("http://127.0.0.1:8080", "app_harness", token)
result = client.execute(
    "economics.ons.datasets", "", {}, "offline-sdk-proposal"
)
assert not result.confirmed
assert result.provider_effect == "not_attempted"
assert result.receipt_id
status = client.execution(result.receipt_id)
assert status.provider_effect == "not_attempted"
print(status.status, status.receipt_id, status.provider_effect)
```

This mirrors the existing smoke-test SDK contract. The app must remain ungranted for the operation. The Go and TypeScript clients live in [sdk/go](../sdk/go) and [sdk/typescript](../sdk/typescript); consult their exact source and [SDK contract](PUL_NEXT_F16_REST_SDK.md). No public package-manager installation is promised.

## 7. Execution state machine for any harness

| Observed result | Harness behaviour |
| --- | --- |
| completed + live + confirmed_success | Report the recorded confirmed result; respect output confidentiality |
| approval_required | Preserve approval/receipt identifiers; await separate authorised operator |
| in_progress | Read scoped status; no duplicate dispatch |
| not_attempted | No provider dispatch recorded; explain denial/block; change only with authorised policy/connection and a new logical proposal |
| uncertain or missing response after submission | Preserve original key and input fingerprint; reconcile through scoped status and authorised provider read/operator before any retry |
| failed, rejected, expired, cancelled | Report failure/decision; do not imply external rollback |
| simulated / mock / replay | Label non-live; never claim provider effect |
| Unknown status or malformed response | Fail closed; report unresolved outcome |

The SDK's confirmed property already enforces completed/live/confirmed_success. Do not retry writes automatically. A provider might have acted before a response was lost. Receipts and signed histories are evidence of recorded observations, not guarantees of provider truth.

## 8. Integration acceptance checklist

Before treating your harness as integrated, demonstrate: a scoped app discovers only permitted operations; an ungranted operation returns not_attempted; denied resources and foreign receipts are inaccessible; an approval-required operation with missing connection does not dispatch; a duplicate key returns the original receipt; a changed fingerprint under the same key is refused; uncertain results do not trigger blind retry; secrets do not appear in logs or tool arguments. Run actual live reads only with specific authorisation and approved credentials. Test live writes separately in a disposable sandbox with operator approval and independent read-back.

Use [provider contract evidence](PUL_NEXT_F08_CONTRACTS.md), [signed evidence](PUL_NEXT_F19_EVIDENCE.md) and [release status](F22_PUBLICATION.md). File any defect with redacted fixture data and the exact commit.
