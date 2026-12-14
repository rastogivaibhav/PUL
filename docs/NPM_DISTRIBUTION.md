# Package-manager distribution — npm qualification

The public source preview remains available from GitHub. No public npm package, registry scope, PyPI release or package-manager installer has been created. Do not advertise proposed commands as live.

## Architecture

A small dependency-free Node dispatcher selects the matching OS/CPU native package. npm resolves exact-version optional platform dependencies. The platform package contains the byte-identical qualified PUL Go executable and all its release identity, provenance, SBOM, MIT licence and linked third-party notice material. The dispatcher checks the exact platform package identity and embedded per-file digests before launch. It passes arguments to the native process without a shell. There are no install lifecycle scripts or runtime network downloads. Node is required for the npm entry point, but the native executable is unchanged. Unsupported targets, missing optional packages or tampering fail closed.

Proposed names for qualification only: @pul-dev/cli and @pul-dev/cli-{linux,darwin,win32}-{x64,arm64} (Windows x64 only). Availability and publisher ownership are unverified. All fixture package.json files contain private=true, use 0.0.0-f22-ci, and must not be published. The fixture builder explicitly rejects any real release version.

## Evidence

Reuse the five native ZIPs from exact Modernc candidate 522d3607066e4f90fb87aa73868e2f4a794dc8fb, consolidated acceptance run 49360188409 (22/22 successful). The workflow checks the run head and conclusion and specific non-expired artifact identities before reuse. Native archives are SHA-256 checked against the trusted run's manifest; build provenance, SBOM, release identity and notice hashes are validated again. This is packaging qualification on an existing build, not a release of that dependency candidate.

The matrix installs the matching platform tarball and dispatcher in a fresh local consumer using an empty npm cache, offline mode, a deliberately unusable registry URL and ignored lifecycle scripts. Test npm exec -- pul version, exact files, the actual shipped native offline smoke, tampered binary and notice denial, missing-platform failure and uninstall. Installing explicit local tarballs does not certify actual public registry resolution, npx cold-cache fetching or publisher provenance. Those gates require authorised public publication. Temporary GitHub artifacts expire; never use them as public distribution.

## Public release gates (not yet enabled)

1. Resolve all native redistribution decisions and merge the qualified release candidate. Run protected native publication for the exact current main commit; verify anonymous installation and provenance.
2. Review package namespace availability, publisher ownership, npm distribution terms and exact bundled licence scope. Build npm packages from the exact publicly qualified ZIPs and evidence, not CI artifacts. Review a narrowly scoped real-version builder change; preserve the existing native gate. Do not change fixture privacy or use fixture version for release.
3. Verify same-version platform packages, package contents, per-file hashes, all five clean native installations, npm/npx global and cold-cache registry installation, uninstall and upgrade behavior. Use a protected npm publication environment and npm trusted publishing if configured; verify exact versions and registry provenance. No registry tokens or secrets in repository or chat.
4. Document actual names and commands only after anonymous public verification. Follow with the existing Python SDK and TypeScript SDK packages (separate dependency review), GHCR images and native package-manager manifests consuming the same release.

Do not create a second native build system or weaken licence, acceptance, or provenance gates. This branch adds a bounded fixture-only qualification, no new connectors or runtime changes.
