# PUL — Portable Utility Layer

PUL is a local runtime for applications and agents. The app sends a proposed operation with its own token. PUL checks policy, records the outcome and can hold a write for an operator.

## Which version can I try?

**Already have an authenticated preview ZIP?** Follow the [standalone installation rehearsal](docs/F22_PREVIEW.md). It checks the package and exercises default denial without Go or a previous PUL installation. Public download is blocked pending ownership and redistribution review.

[PR #26](https://github.com/rastogivaibhav/PUL/pull/26) introduces the F22 source preview. Use the full commit ID from a passing run when evaluating it. Stable binaries, nightly downloads, public packages and registry images are unpublished.

PUL's first-party code is available under the [MIT License](LICENSE). The ACI-derived catalogue is absent from this experimental core-only tree; historical attribution remains in [Apache-2.0 licence](third_party/aci/LICENSE). See [third-party notices](THIRD_PARTY_NOTICES.md) for attribution. Dependencies retain their own terms.

**Start with the [first governed operation](docs/F22_START.md).** An operator with a trusted build can run the offline exercise without provider credentials. A visitor with only this public repository currently needs a source build. The Go compiler is a build dependency. The installed runtime runs independently.

## Build and try the preview from source

Use a fresh preview checkout, Go matching [go.mod](go.mod) and Python 3.10 or newer. Run from the repository root. The exercise creates temporary state and protected tokens, checks a denied operation and reads its receipt. It makes no provider request.

~~~sh
go mod verify
go build -o pul-preview ./cmd/pul
python -B tests/cli/f09_smoke.py ./pul-preview --sdk
~~~

On Windows use pul-preview.exe in both commands. The [ACOS walkthrough](examples/acos/README.md) shows the equivalent manual setup including `init --operator-token-file`, `PUL_ADMIN_TOKEN_FILE` and separate application credentials. Never give an app the operator token.

## Operations

- [Local SQLite storage and backups](docs/PUL_NEXT_F02_SQLITE.md)
- [Named connections and protected credential input](docs/PUL_NEXT_F04_CONNECTIONS.md)
- [SDK and REST contract](docs/PUL_NEXT_F16_REST_SDK.md)
- [Preview verification, platform coverage and installation lifecycle](docs/PUL_NEXT_F22_DISTRIBUTION.md)
- [Signing, image verification and private pilot measurements](docs/F22_OPERATIONS.md)
- [Third-party notices](THIRD_PARTY_NOTICES.md)

An operation grant controls permission. A named connection separately binds the provider identity to an app and operation. A receipt reporting `not_attempted` means no provider effect was attempted. Reconcile uncertain writes before retrying.
