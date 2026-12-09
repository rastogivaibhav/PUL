# Governed Banking API Execution — sandbox release candidate RC.1

**AGS Sovereign + PUL | read-only Revolut Business Sandbox | December 2026**

## What this release demonstrates

An authorised application submits an account-list request to the actual AGS Sovereign control plane. The policy engine compiles the registered agent's governance envelope and issues a real decision. Only a permitted decision creates a short-lived Ed25519 grant bound to the exact PUL request, caller identity and one-time nonce. PUL verifies the grant and calls the fixed Revolut sandbox host using server-side credentials and request signing. AGS's evaluation ID is linked to PUL's receipt. ESCALATE and DENY cannot dispatch; a sufficiently severe violation automatically quarantines the agent. Restarting AGS preserves quarantine and the ledger.

```text
Agent -> AGS Sovereign (policy + enforcement + PostgreSQL ledger)
      -> authenticated TLS / short-lived signed grant
      -> PUL (verify + idempotency + connector + receipt)
      -> Revolut Business Sandbox GET /accounts
```

AGS is the governing authority; PUL is the execution runtime. There is no PUL-to-AGS authorisation callback. No provider tokens or private keys are available to the agent.

## Proven baseline and release evidence

The first full live integration passed on 9 December 2026, run [48409714154](https://github.com/rastogivaibhav/PUL/actions/runs/48409714154), AGS commit `5f47d3a7e73eab2768a876ff1cf645e0656bf60f`, PUL commit `ba4d6933e40f3bafbce32c23b4ddd87ab5bf9bfe`. The new release-candidate workflow pins a subsequent AGS revision and adds independent dispatch counting and unsigned request rejection. A new release is accepted only when that workflow passes and produces its artifact; previous success is not evidence for a new revision.

Download **governed-banking-sandbox-rc** from the successful workflow's Artifacts section (private GitHub access required). The archive contains manifest.json with exact source revisions, test checkpoints, run link, image ID and binary digest; README.md; SHA256SUMS; and the built PUL Linux amd64 binary. Verify it on Linux with `sha256sum -c SHA256SUMS`. No account payloads, raw execution receipts, runtime databases, secrets or private keys are packaged. AGS is built from the pinned source, not shipped as an OCI image. This is a controlled engineering demonstration bundle, not a signed distribution or a reproducible-bit-for-bit build.

## Reproduce the validated scenario

Use the PUL feature branch `feature/starling-governed-read` and the workflow [.github/workflows/full-ags-revolut.yml](../.github/workflows/full-ags-revolut.yml). Review its exact AGS revision before starting. The branch name is historical: Revolut is the only selected live provider.

1. In PUL repository Actions secrets, configure `AGS_REPO_READ_TOKEN` (fine-grained Contents read-only on ags-sovereign1), `PUL_CONNECTOR_REVOLUT_TOKEN` (sandbox Business API token) and `PUL_CONNECTOR_REVOLUT_SIGNING_KEY` (sandbox private signing key, supported Ed25519 encoding). Do not paste keys into issues, logs, chat or documentation.
2. Run the full integration workflow on the reviewed branch (use the Actions Run workflow button where available; the workflow also triggers when its file changes on that feature branch). Use only an isolated sandbox runner with fresh database and file store. The workflow checks out the pinned AGS source, builds the real Go PUL binary and AGS Docker image, starts PostgreSQL 16, creates ephemeral API credentials and an Ed25519 AGS keypair, and configures private loopback TLS.
3. The acceptance script registers a fresh synthetic bank agent and jurisdiction, validates its envelope, submits the permitted account-list operation, checks the provider marker and response hash, and correlates the actual AGS ledger with the PUL receipt.
4. It submits synthetic balance requests that require ESCALATE and DENY; neither may create an execution receipt. It confirms quarantine, rejects single-admin reinstatement, verifies the hash chain, verifies Alembic head 007_runtime_schema, restarts AGS and repeats the blocked request. The TLS proxy records exactly one successful AGS dispatch across the scenario. A separate direct PUL probe with a valid app token but no grant must fail with HTTP 403 and create a denial receipt.
5. Check the green job and download the release artifact. If any step fails, treat the candidate as not accepted; diagnose logs without exposing secrets or actual banking response bodies. The workflow tears down the isolated runtimes and deletes the ephemeral PUL state.

## Five-minute stakeholder demonstration

- Explain the split: AGS decides; PUL executes. Present the architecture above and the workflow run link.
- Show the real PERMIT -> signed GET /accounts checkpoint and correlated audit evidence. Do not display account balances, names, numbers, or API secrets.
- Show the synthetic ESCALATE and DENY checkpoints; show one actual dispatch in the proxy count, and show the independent unsigned bypass rejection.
- Show automatic quarantine and the failed single-admin reinstatement, then restart recovery and verified ledger chain.
- Close with the boundaries: one read-only sandbox use case, clear next steps for customer pilot readiness.

## Interfaces and operating boundaries

Public AGS route: POST /v1/banking/revolut/execute, using the configured dedicated operator key. Request body: {"operation":"banking.revolut.accounts","input":{}}. AGS owns the agent ID; do not supply a caller-chosen identity. An execution grant is generated only server-side; never expose PUL bearer tokens or AGS signing seeds. Use trusted TLS and an egress allowlist. PUL uses a fixed sandbox API hostname and GET methods only. The balance connector exists, but only synthetic blocked balance requests have been exercised in the full acceptance; permitted live balance is not yet validated.

## Release boundaries and next gates

- Read-only account listing validated; no payments, production credentials, production endpoints or unattended customer deployment.
- Provider request signing is applied by PUL; the successful response does not independently establish that Revolut enforced the signature. No unsigned provider fallback in PUL.
- The 60-second P99 ceiling under 500 simultaneous requests is a temporary functional test criterion, not a customer SLA; the original 100ms optimisation target stays visible.
- Broader static analysis, independent security review, secret rotation, multi-tenant credential isolation, distributed recovery, production-grade durable PUL storage, operational SLOs and support runbooks remain pilot/production gates.
- No merge, public release, registry publication or permanent deployment is implied by this bundle.

Commercial positioning: **governed read-only external API execution for enterprise agents**, demonstrated with a banking sandbox. Do not market this as a certified open-banking platform, a payment solution or a production-ready security guarantee.
