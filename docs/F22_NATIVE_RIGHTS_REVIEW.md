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
