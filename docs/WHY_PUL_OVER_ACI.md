# Why teams would use PUL over ACI

PUL is not trying to become a broad integration marketplace. ACI is a strong reference for catalog breadth and MCP/tool integration. PUL's wedge is a narrower production-runtime problem: AI applications in one ecosystem need a shared, governed way to act on external systems.

## PUL's product wedge

Use PUL when you want:

1. **CLI-first local/server runtime**
   - Install as a small Go binary or Docker image.
   - Run locally with file-backed state during development.
   - Promote to server mode behind a shared runtime.

2. **App-first governance, not only agent/tool exposure**
   - Every call identifies the app, agent, and user.
   - App policies control which operations can run.
   - This fits ecosystems like ACOS, GovAgn, EAPulse, OpsIntel, and AgentKraft.

3. **Approvals and receipts as mandatory primitives**
   - Risky operations return approval requests.
   - Approval execution updates the original receipt.
   - Success, denial, failure, pending approval, approval execution, and rejection all create auditable evidence.

4. **Provider-qualified operation names**
   - PUL names operations as `domain.provider.verb`.
   - Example: `ticket.servicenow.create`, `chat.slack.post_message`, `repo.github.create_issue`.
   - This avoids premature abstraction while keeping room for v2 capability aliases.

5. **Cloud-agnostic execution plane**
   - No hard dependency on AWS, Azure, GCP, or one vendor runtime.
   - The design is single binary + Docker first, Kubernetes later.

6. **Shared connector spine for multiple AI products**
   - The goal is to remove repeated connector code from multiple apps, not to host a public marketplace.

## When ACI is likely better

Use ACI or similar platforms when the primary requirement is:

- a large prebuilt integration catalogue;
- an existing developer portal experience;
- marketplace-style tool discovery;
- Python/FastAPI ecosystem fit;
- broader MCP tool platform adoption.

## When PUL is likely better

Use PUL when the primary requirement is:

- production execution governance for your own app ecosystem;
- receipts and approvals by default;
- explicit app/agent/user caller identity;
- a CLI-first installable runtime;
- local-first and cloud-agnostic operation;
- controlled first-party connectors for high-value enterprise systems.

## Strategic positioning

ACI exposes many tools. PUL controls how your ecosystem acts.

PUL's north star remains:

> No AI app talks directly to external tools. Every app goes through PUL for auth, policy, approval, execution, and receipts.
