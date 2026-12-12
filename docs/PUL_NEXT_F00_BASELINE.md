# PUL Next F00 baseline and publication boundaries

Base: `1a08341ae6d2333af202b27a995bd64376f9349f`. Existing main workflow run [48326324040](https://github.com/rastogivaibhav/PUL/actions/runs/48326324040) recorded successful vet, race-enabled tests and build. This is historical evidence; fresh exact-base and branch results are required.

- F00-T01: exact original base in isolated worktree; CI output records SHA, toolchain, vet, race tests and build.
- F00-T02: deterministic characterization of allow, deny, approval, duplicate and legacy MCP-style HTTP calls using an in-process fixture. No live provider or standard MCP claim.
- F00-T03: scan fetched Git history (all fetched branches/tags) with pinned Gitleaks 8.30.1, SHA-256 verified. Only status is logged. Deleted/unreachable history and scanner false negatives are outside this proof; candidate matches require private triage.
- F00-T04: this document records unresolved owner decisions. No root licence is visible at base; preserve third_party/aci/LICENSE and THIRD_PARTY_NOTICES.md. Owner must confirm employment/IP rights, imported catalogue provenance, appropriate licence and any patent implications before distribution. Repository remains private. No public release or history rewrite authorized.

Current contract inventory: app registration and token-authenticated /v1/execute; deny-by-default operation grants; approval queue; receipts; app-scoped idempotency; legacy /mcp/tools and /mcp/call (not MCP conformance). Known issues remain: query admin token, ignored receipt persistence failures, interrupted reservation removal, global provider credentials, dry-run result ambiguity and incomplete SQL driver distribution. These are future F01–F08 remediation, not F00 success claims.

Karpathy review: upstream skill blob 6a62d0441753157ca6ca50479e490c2948033adb re-read; reuse existing tests and add one cross-interface characterization test. VCR: proof and trust take priority over new features. No production runtime code changes in F00.

Review boundary: keep F00 REVIEW_PENDING until acceptance results and owner review; verify merged main before unlocking F01/F02. A clean scan is not a substitute for licensing or security review.
