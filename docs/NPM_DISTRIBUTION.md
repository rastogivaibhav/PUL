# Package-manager distribution — npm qualification

The public source preview remains available from GitHub. No public npm package, PyPI release or public package-manager installer has been created. The owner confirmed the personal npm scope @rastogivaibhav on 17 December 2026; registry authentication and availability of the six package names are not independently verified. Do not advertise proposed commands as live.

## Architecture

A small dependency-free Node dispatcher selects the matching OS/CPU native package. npm resolves exact-version optional platform dependencies. The platform package contains the byte-identical qualified PUL Go executable and all its release identity, provenance, SBOM, MIT licence and linked third-party notice material. The dispatcher checks the exact platform package identity and embedded per-file digests before launch. It passes arguments to the native process without a shell. There are no install lifecycle scripts or runtime network downloads. Node is required for the npm entry point, but the native executable is unchanged. Unsupported targets, missing optional packages or tampering fail closed.

Confirmed intended public package names (not published): @rastogivaibhav/cli, @rastogivaibhav/cli-linux-x64, @rastogivaibhav/cli-linux-arm64, @rastogivaibhav/cli-darwin-x64, @rastogivaibhav/cli-darwin-arm64 and @rastogivaibhav/cli-win32-x64. Public package name availability and authenticated publisher ownership still require verification. All fixture package.json files contain private=true, use 0.0.0-f22-ci, and must not be published. The fixture CLI remains private-only; a separate public preparation entry point checks the immutable native release and strict licensing. Use the owner's confirmed personal scope, rastogivaibhav, for the public candidate workflow. The qualification scope remains separate.

## Evidence

Reuse the five native ZIPs from exact Modernc candidate 522d3607066e4f90fb87aa73868e2f4a794dc8fb, consolidated acceptance run 49360188409 (22/22 successful). The workflow checks the run head and conclusion and specific non-expired artifact identities before reuse. Native archives are SHA-256 checked against the trusted run's manifest; build provenance, SBOM, release identity and notice hashes are validated again. This is packaging qualification on an existing build, not a release of that dependency candidate.

The matrix installs the matching platform tarball and dispatcher in a fresh local consumer using an empty npm cache, offline mode, a deliberately unusable registry URL and ignored lifecycle scripts. Test npm exec -- pul version, exact files, the actual shipped native offline smoke, tampered binary and notice denial, missing-platform failure and uninstall. Installing explicit local tarballs does not certify actual public registry resolution, npx cold-cache fetching or publisher provenance. Those gates require authorised public publication. Temporary GitHub artifacts expire; never use them as public distribution.

## Public release gates (not yet enabled)

1. Resolve all native redistribution decisions and merge the qualified release candidate. Run protected native publication for the exact current main commit; verify anonymous installation and provenance.
2. Review package namespace availability, publisher ownership, npm distribution terms and exact bundled licence scope. Run the manual npm-publish.yml preparation workflow on the exact immutable native release commit on main with the confirmed npm scope. It checks all 18 public assets, verifies their original GitHub attestations and strict rights, builds six real-version tarballs and tests all five platforms offline. No registry publishing occurs in this workflow. Do not change fixture privacy or use fixture version for release.
3. Verify same-version platform packages, package contents, per-file hashes, all five clean native installations, npm/npx global and cold-cache registry installation, uninstall and upgrade behavior. Use a protected npm publication environment and npm trusted publishing if configured; verify exact versions and registry provenance. No registry tokens or secrets in repository or chat.
4. Document actual names and commands only after anonymous public verification. Follow with the existing Python SDK and TypeScript SDK packages (separate dependency review), GHCR images and native package-manager manifests consuming the same release.

Do not create a second native build system or weaken licence, acceptance, or provenance gates. This branch adds a bounded private qualification and protected public candidate preparation, no new connectors or runtime changes.

## First npm publication (after the public candidate workflow passes)

No package creation form or npm organisation is necessary. The owner selected @rastogivaibhav; verify authenticated control in the npm account UI before staging. Existing package ownership must be checked before staging. For the first publication, use npm's authenticated, stage-only path from the exact qualified tarballs, never publish fixtures. The owner can sign in with npm login on their own machine (no password or token in chat), or configure a short-lived, namespace-scoped stage-only credential in a protected GitHub environment for CI. Do not create such a credential until the qualified candidate exists. npm trust requires an existing package; configure OIDC after the first authorised package creation. Stage the five native packages first and approve with the account's 2FA, then stage and approve the dispatcher with its exact optional dependency pins. Use the preview tag; verify anonymous cold-cache npm/npx and all versions before changing the default tag or advertising installation. The automated staging workflow and first registry resolution remain separate, unqualified tasks. See https://docs.npmjs.com/staged-publishing/ and https://docs.npmjs.com/cli/v11/commands/npm-trust/.

## Intended consumer commands (only after verified public publication)

```sh
npm install -g @rastogivaibhav/cli@0.22.0-preview.1
pul version
npx --package=@rastogivaibhav/cli@0.22.0-preview.1 -- pul version
```

These are target commands, not available installation instructions today. The public preparation workflow defaults to the confirmed scope; staging, account-owner approval and anonymous registry verification remain required.

## Authenticated staging workflow

The manual `npm-stage.yml` workflow consumes the exact successful `npm-publish.yml` run for the immutable native release commit on main. No compilation, package regeneration, or private fixture promotion. Stage only after strict native rights clearance, native publication and five-platform public candidate verification. Configure GitHub environment `pul-npm-release` with main-only branch policy, independent required reviewer, prevent self-review and no administrator bypass. Store a scoped read-only GitHub settings token as `PUL_RELEASE_SETTINGS_READ_TOKEN` and the owner's short-lived npm granular **Read and write (stage only)** token restricted to the personal scope `@rastogivaibhav` as `PUL_NPM_STAGE_TOKEN` in that environment. No token in source or chat; do not disable npm 2FA. The token's stage-only setting is selected by the owner in npm, not inferred by the workflow. npm 11.15.0 and Node >=22.14 are required. See https://docs.npmjs.com/about-access-tokens/ and https://docs.npmjs.com/staged-publishing/.

Run with the exact commit, successful candidate run ID and phase `platforms`. The workflow validates the six candidate tarballs, pinned release identities, integrity, notice bytes, dispatcher dependency pins, authenticated owner and registry lookup results before staging the five platform packages. It stops on an unexpected existing package, a duplicate stage, or any error; partial stages require owner inspection, not blind retry. Review stages in npm's Staged Packages tab and approve with 2FA. Run the workflow again using the same candidate run ID and phase `launcher`; it requires that all five public registry integrity values equal the qualified tarballs before staging the dispatcher. Approve the dispatcher with 2FA. No automatic approval, direct publication, dist-tag changes or secret logging. Initial staging may create npm's public 0.0.0-stage placeholder; the actual package is not public until approved. The explicit preview tag is used; do not advertise an unversioned install until default-tag policy is separately reviewed. Verify anonymous cold-cache `npm install -g @rastogivaibhav/cli@0.22.0-preview.1` and npx on supported platforms. Revoke the bootstrap token and use stage-only trusted publishing for subsequent releases. Offline tests exercise simulated registry responses, not live npm authentication.
