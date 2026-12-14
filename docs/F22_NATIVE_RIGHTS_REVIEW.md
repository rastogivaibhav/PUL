# Native distribution rights review — 14 December 2026

Evidence: [linked licence collection](https://github.com/rastogivaibhav/PUL/actions/runs/49240877897), artifact 16729973677, exact source b9cdbc2a753d24e3d351ab3f0c680ac47a4fe9de. All collected notice file SHA-256 hashes were independently checked against the evidence inventory. The version-and-notice-set lock records review of 16 permissive dependency notice sets, with four module sets plus the Go toolchain still blocked (subject to exact-head qualification). Approval is scoped to the native binary and required notices, not an independent legal opinion, source redistribution or an SDK release. The strict gate excludes npm packages only from the native package decision; the allowlisted native archive does not contain npm packages. Preserve all required terms, disclaimers and attribution.

## Outstanding
- MCP SDK transition: MIT/Apache code and CC-BY documentation; prove documentation/other licensed material not embedded in linked files.
- Modernc libc: collected GPLv2 COPYING is under testdata/nsz.repo.hu/libc-test/src/math/crlibm, absent from linked package names. Package names alone do not prove generated source or embedded-data exclusion. Musl COPYRIGHT-MUSL references additional source-file notices. Review linked sources and verify that test material is not incorporated.
- Modernc memory: logo attribution is separate; verify it is not embedded.
- Modernc SQLite: verify generated C-to-Go and embedded source notices.
- Go: distinguish linked stdlib/vendor notices from compiler/test and optional crypto notices.

Do not publish until remaining reviews, package notice checks, exact-version acceptance and protected publication checks pass. The historical ACI attribution remains in the repository; the catalogue-free archive excludes the manifests.

## YAML remediation
The original MIT terms and NOTICE remain in the module corpus. The full Apache-2.0 text is supplied from SPDX license-list-data v3.28.0, blob `137069b823873b8bcf42979bcf8e9371052d26a2`, validated on build and asserted byte-for-byte in the archive. The approval is limited to this native distribution scope and exact dependency version.

## Selected source decision — PR #30 evidence
[Run 49266801053](https://github.com/rastogivaibhav/PUL/actions/runs/49266801053), artifact 16741271253. MCP (51 selected Go files) and memory (6) have no selected embedded/object assets or testdata. Their selected copyright headers reference the collected permissive licence texts; native scope approved. This does not approve documentation or logo redistribution. 18 of 21 module/toolchain decisions now approved, with three blockers: libc, SQLite, Go.

Libc: selected generated files actually contain GPL/LGPL notices (e.g. limits/limits_darwin_amd64.go, sys/types/types_linux_amd64.go, pthread/pthread_windows_amd64.go and uuid/uuid/uuid_linux_amd64.go). These may be generated header declarations/constants rather than linked copyrightable implementation; the evidence does not settle this. Do not infer approval from the module-level BSD label or newer upstream release documentation. SQLite: five selected source files have truncated marker lists, so embedded third-party attribution review is incomplete. Go: selected source contains Sun, Cephes, fiat-crypto and Inferno terms not necessarily covered by collected top-level notice files. No release until resolved.

## Source-level remediation
The 24 Go source files containing identified additional attributions (SunPro, Cephes, fiat-crypto, Inferno and public-domain notices) are pinned by SHA-256 from selected-source evidence run 49266801053. The native package now extracts their verbatim notices and verifies them against the exact toolchain and archive. Approval remains blocked until qualification and review of the full terms. The Modernc evidence job now emits complete lexical comment groups rather than truncated keyword snippets and AST declaration counts for selected limits, pthread, sys/types and uuid files. Zero function bodies is useful evidence, not a legal determination: variables, initializers, translated macros and mixed provenance still require inspection. The pinned SQLite amalgamation is public-domain upstream; review generated platform-specific comment evidence for additional third-party rights. No change to MIT or dependency versions.
