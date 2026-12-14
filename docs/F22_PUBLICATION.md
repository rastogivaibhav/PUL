# Protected native preview publication

The manual workflow f22-publish.yml is main-only and exact-commit-bound. It is not a publication authorization bypass. All consolidated acceptance jobs, the strict rights review, security checks, reproducible actual-version build and five native tests must pass. The public asset allowlist excludes the disposable CI signing keys and signatures. The only release is v0.22.0-preview.1.

Before dispatch, configure the GitHub environment **pul-public-release** with a required independent reviewer, prevent self-review, main-only deployment branch policy, and no admin bypass. Enable immutable releases in repository settings. Add an environment secret PUL_RELEASE_SETTINGS_READ_TOKEN with repository Administration read permission (and only the permissions necessary to read deployment settings); do not supply a token in chat or source. This read-only settings credential is not a signing key. The job checks the settings before OIDC-backed attestation and publication. If API permissions are insufficient, the workflow fails closed.

No workflow dispatch from a feature branch. The publishing job uses the verified build artifact, not a rebuild or an arbitrary uploaded file. It verifies keyless attestations before creating a draft, downloads and compares the draft assets, then publishes. Failed draft qualification requires investigation; never overwrite a tag or existing release. The final job performs an unauthenticated download and install test.

The pipeline is unqualified until tested on an approved main commit; no production signing material or tag was created by this change.
