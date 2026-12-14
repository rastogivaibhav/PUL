<p align="center">
  <img src="docs/assets/pul-mark.svg" width="72" height="72" alt="PUL mark">
</p>

<h1 align="center">PUL — Portable Utility Layer</h1>
<p align="center"><strong>Connect APIs. Govern every action. Know what happened.</strong></p>
<p align="center">A portable, self-hosted execution and integration runtime for AI agents, applications and developer tools.</p>
<p align="center">
  <a href="LICENSE"><img alt="First-party code: MIT" src="https://img.shields.io/badge/first--party-MIT-0d9488"></a>
  <a href="go.mod"><img alt="Go 1.26.12" src="https://img.shields.io/badge/Go-1.26.12-007d9c"></a>
  <a href="docs/PUL_NEXT_F12_NATIVE_MCP.md"><img alt="Native MCP" src="https://img.shields.io/badge/MCP-native-334155"></a>
  <a href="docs/F22_PUBLICATION.md"><img alt="Source preview" src="https://img.shields.io/badge/distribution-source%20preview-92400e"></a>
</p>

<p align="center">
  <a href="#quickstart">Quickstart</a> ·
  <a href="#integrations">Integrations</a> ·
  <a href="AGENTS.md">For agents</a> ·
  <a href="docs/AGENT_INTEGRATION.md">Integration guide</a> ·
  <a href="docs/ARCHITECTURE.md">Architecture</a> ·
  <a href="docs/index.html">Landing page source</a>
</p>

> **Release status:** source preview. Public binary downloads and package registries are not yet available. Third-party redistribution review and protected publication are separate release gates. The MIT licence covers first-party PUL code; dependencies retain their own terms. See [release procedure](docs/F22_PUBLICATION.md) and [notice inventory](THIRD_PARTY_NOTICES.md).

## Why PUL?

Connecting an agent to an API is only the beginning. Can it perform this particular operation, on this resource, using this identity? Did the operation reach the provider? What should happen if the response was lost after a write?

PUL puts deterministic controls and durable evidence between a caller and an external action. It is model- and framework-independent: callers use MCP, REST, the CLI or an SDK.

| Connect | Govern | Execute | Prove |
| --- | --- | --- | --- |
| Native adapters, scoped search, OpenAPI imports | Application identity, named credentials, policy, held approvals | Bounded requests, idempotency, explicit live/mock/replay modes | Receipts, signed evidence, uncertain-outcome reconciliation |

```mermaid
flowchart LR
  A["Agent / application"] --> B["MCP · REST · SDK · CLI"]
  B --> C["PUL: identity + policy + connection"]
  C -->|denied| R["Receipt: not_attempted"]
  C -->|approval required| D["Operator approval"]
  C -->|permitted| E["Governed dispatch"]
  D -->|approved + revalidated| E
  E --> P["Native / reviewed API / federated peer"]
  E --> F["Durable receipt + evidence"]
  F --> U["Reconcile uncertainty before retry"]
```

A receipt is evidence of what PUL observed, not independent proof of a provider's state. A timeout does not imply rollback. An HTTP success code alone is not a confirmed external effect.

## Quickstart

Try a real local runtime, without provider credentials or external writes. From a trusted checkout (Go version in [go.mod](go.mod), Python 3.10+):

```sh
git clone https://github.com/rastogivaibhav/PUL.git
cd PUL
go mod verify
go build -o pul-preview ./cmd/pul
python -B tests/cli/f09_smoke.py ./pul-preview --sdk
```

On Windows, name the executable `pul-preview.exe` in both commands. This existing test creates an isolated temporary SQLite store, starts a loopback runtime, registers an app, verifies default denial with `not_attempted`, reads the receipt with the Python SDK and verifies a held write cannot enter the approval queue without its named connection. It stops the runtime and removes its fixture. It does **not** call an external provider. Expect the F09 native binary smoke PASS message. See [manual setup](examples/acos/README.md) for persistent operator-managed use.

No public installer URL is advertised until protected publication succeeds. For an operator-provided verified archive, see [preview installation](docs/F22_PREVIEW.md).

## Integrations

Nine native provider categories are registered. The table describes bounded implemented contracts, **not blanket live certification**. Credentialed operations depend on configuration, app grants and provider permissions.

| Provider | Implemented operation families | Connection profile |
| --- | --- | --- |
| GitHub | Code search, create issue, comment | Named token / GitHub OAuth |
| Gmail | Search, read, draft | Named access token; no send |
| Slack | Identity check, post message, create channel | Named token |
| Jira Cloud | Search, create, transition | Explicit legacy compatibility configuration |
| ServiceNow | Ticket search/create/update, incident create/update | Explicit legacy compatibility configuration |
| Companies House | Company search, profile | Explicit legacy API key configuration |
| ONS | Dataset discovery and detail | Public read |
| Environment Agency | Latest readings | Public read |
| Generic REST | GET and bounded POST contract | Allowlisted public HTTPS GET; standalone POST restricted |

[Provider contract tests and live-probe procedure](docs/PUL_NEXT_F08_CONTRACTS.md) · [Connection setup](docs/PUL_NEXT_F04_CONNECTIONS.md)

### Bring another API

PUL includes a deterministic OpenAPI compiler and reviewed installation flow. An imported specification is catalogue metadata until an operator explicitly reviews its digest and installs the supported execution profile. Runtime grants and named credentials are separate; generated operations require approval.

```sh
pul openapi generate spec.json --provider example --out pul.manifest.json
pul openapi review spec.json --provider example
```

Read the [full contributor and installation workflow](docs/PUL_NEXT_F20_OPENAPI.md) before enabling execution. The independent compiler benchmark generated **1,086 catalogue-only contracts from 1,907 official GitHub and Stripe operations** ([evidence](https://github.com/rastogivaibhav/PUL/actions/runs/49274086533)). This is generation coverage, not 1,086 installed or live-certified tools. The old ACI-derived catalogue is no longer bundled; [historical attribution](THIRD_PARTY_NOTICES.md) remains.

## Integrate PUL into an agent or harness

Start with [AGENTS.md](AGENTS.md) and the [agent integration guide](docs/AGENT_INTEGRATION.md). The API is independent of the model and orchestration framework.

| Interface | Use |
| --- | --- |
| [Native MCP stdio](docs/PUL_NEXT_F12_NATIVE_MCP.md) | Local MCP clients with a clean launcher and scoped app token |
| [Remote HTTPS MCP](docs/PUL_NEXT_F18_REMOTE_MCP.md) | Separately configured TLS gateway; optional external OAuth introspection |
| [REST API](api/openapi.v1.json) | Explicit app-scoped execution, discovery, status and cancellation |
| [Python](sdk/python), [TypeScript](sdk/typescript), [Go](sdk/go) SDKs | Source-based local clients with no automatic write retry |
| [CLI](docs/PUL_NEXT_F09_ONBOARDING.md) | Developer workflows, local operator setup and diagnostics |
| [Federation](docs/PUL_NEXT_F21_FEDERATION.md) | Explicitly configured trusted runtime-to-runtime delegation |

For agent integrations, do not hand the agent an operator token or provider credential. Register a scoped app, grant only the necessary operations, discover the permitted tools and use stable idempotency keys for writes. Interpret `approval_required`, `in_progress` and `uncertain` as non-success states. Keep approvals separate from the caller.

## Engineering evidence and boundaries

PUL includes local SQLite persistence and backups, encrypted credential custody, resource-scoped grants, deterministic approval binding, replay, signed receipt history, bounded telemetry, scoped discovery and federation. These are implemented and qualified to the extent recorded in the repository; controlled fixtures are not independent production deployments.

- [Persistence and recovery](docs/PUL_NEXT_F02_SQLITE.md) · [Execution lifecycle](docs/PUL_NEXT_F03_EXECUTION.md) · [Policy and approval](docs/PUL_NEXT_F05_POLICY.md)
- [Evidence](docs/PUL_NEXT_F07_EVIDENCE.md) · [Signing and observability](docs/PUL_NEXT_F19_EVIDENCE.md) · [Mock/replay](docs/PUL_NEXT_F13_REPLAY.md)
- [Security boundary](docs/SECURITY_BASELINE.md) · [Consolidated acceptance workflow](.github/workflows/f00-f22-acceptance.yml)
- [Architecture](docs/ARCHITECTURE.md) · [Release and native redistribution review](docs/F22_NATIVE_RIGHTS_REVIEW.md)

Local execution is not a hostile-host sandbox. Named provider connections and OAuth coverage vary. Real-client, live-provider, managed tenancy and external deployment qualification remain distinct. Do not expose the local operator REST listener to untrusted networks.

## Contribute

For a new connector, begin with an official specification, a bounded operation contract, negative tests and a documented credential model. Do not claim execution from catalogue metadata. Keep changes small and preserve the governance boundary. See [AGENTS.md](AGENTS.md), [integration packs](docs/INTEGRATION_PACKS.md) and [connector contract harness](docs/PUL_NEXT_F08_CONTRACTS.md).

```sh
go mod verify
go vet ./...
go test -race -count=1 ./...
```

Report issues with synthetic inputs, the exact commit and redacted evidence; never include tokens, approval payloads or sensitive provider data.

## Licence

[MIT](LICENSE) for first-party code. Third-party dependencies and historic attribution are governed by their own terms; see [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md). Binary publication remains subject to the strict release gate.
