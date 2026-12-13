# F22 distribution evidence • 13 December 2026

PR 26 on rastogivaibhav/PUL, feature/pul-next-F22-distribution into main at aacafcf47111db6a3d99296ebe5f362ce37c17f3. Clean baseline 34a50aa92d51a42a9de31e9a518691c1457b21ee descends by four commits from 99adc85244572b1685760afbb9cdb8800f59a6c7. No Git tags advertised during inspection. [Baseline 17 jobs](https://github.com/rastogivaibhav/PUL/actions/runs/49175205571) and [regression](https://github.com/rastogivaibhav/PUL/actions/runs/49175205478) passed.

First standalone installer revision 88fadf47d650c4e512f8bde04f488391b460b2d8 has [regression](https://github.com/rastogivaibhav/PUL/actions/runs/49180196695) and [acceptance logs](https://github.com/rastogivaibhav/PUL/actions/runs/49180196667). Review each later SHA separately. The exact push run records time, runner, commands and outcomes. Retrieve f22-review-evidence from gate_14_distribution for the current run attempt. CI evidence expires with Actions retention. Preserve the reviewed manifest and checksums independently before authorising release.

| Gate | Evidence and outstanding work |
|---|---|
| D01 | Blocked. Run python3 -B scripts/release/licensing.py --modules --strict on the pinned Go builder. Inventory mode lists paths, npm lock entries, Go module notice digests and heuristic licence families. No heuristic grants redistribution rights. |
| D02 | Controlled builder checks clean HEAD, supplies timestamp and commit to pul version. No tag or production signature. |
| D03 | Five reproducible ZIP targets. tests/cli/f22_preflight.py compares notices and instructions. MIT licence required in every evidence ZIP. Complete dependency notices outstanding. |
| D04 | Per-ZIP SHA-256, embedded CycloneDX inventory and custom provenance. CI signatures are disposable. Independent signed provenance outstanding. |
| D05 | Read-only main dispatch preflight reuses acceptance and requires strict D01. No privileged publisher enabled. Protected environment, independent signing and immutable tags remain unqualified. |
| D06 | tests/cli/f22_preview.py exercises the Linux amd64 ZIP in an empty directory with isolated PATH. No public endpoint tested. |
| D07 | Reinstall, unmanaged prefix, modified data and uninstall tests. Existing consumer and Debian tests exercise revision changes with the same binary. No real previous preview for migration testing. |
| D08 | docs/F22_PREVIEW.md covers the operator kit only. Anonymous retrieval and independently timed developer trial outstanding. |
| D09 | Require all 17 push jobs and PUL CI for the same SHA. Four URL audit candidates at 88fadf4 were three test fixtures and one localhost documentation example. |
| D10 | No release authority in preflight. Separate owner approval required for tag, signing, GitHub prerelease and any registry. Never publish CI artifacts. |

## Rights review

The recovery commits aa68894 and 1a08341 require confirmation of authorship, employment rights and authority to licence the recovered archive and follow-up changes. The first-party MIT notice names Vaibhav Rastogi, 2026. Reconcile the imported ACI revision with upstream notices, preserve Apache-2.0 and modification disclosures. Review linked module and nested third-party texts against each SBOM and include required notices. Exclude npm tooling and SDK packages from native ZIP distribution. Record reviewed decisions in policy before binary distribution. The root MIT licence excludes third-party material.

## Proposed release notes

v0.22.0-preview.1 would introduce an offline first-run exercise, explicit binary identity and per-user installation. Scope the first channel to GitHub Releases after authenticated signing and native validation. Do not advertise container, SDK registry, package-manager or production support. Rehearsal timing excludes download and trust provisioning.
