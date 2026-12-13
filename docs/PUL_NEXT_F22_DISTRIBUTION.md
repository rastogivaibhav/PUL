# Distribution and developer pilots

Start with the [native exercise](F22_START.md) and [offline signing, image and cohort procedures](F22_OPERATIONS.md). The earlier seven-field schema below is retained for historical test context only. Use the current cohort schema for all pilot work.

F22 is a source preview. There is no public package, production signing key or published pilot result. The verified F21 base is `aacafcf47111db6a3d99296ebe5f362ce37c17f3` ([acceptance](https://github.com/rastogivaibhav/PUL/actions/runs/49147767034), [regression](https://github.com/rastogivaibhav/PUL/actions/runs/49147767074)).

## Five-minute offline exercise

Start with a trusted checkout, Python 3.10+ and a verified native PUL binary. Use a disposable account with no existing PUL configuration. Start the clock when the pilot receives the package. Record any prerequisite or trust setup delays separately. The goal is to confirm a real policy denial without contacting a provider.

From the repository root, replace the path with the absolute path to your verified executable.

```sh
python3 tests/cli/f09_smoke.py /absolute/path/to/pul
```

Look for `F09 native binary smoke PASS`. The exercise initialises temporary SQLite state, tests credential input, starts a loopback runtime, checks readiness, registers an app and tries the ONS datasets operation without a grant. It expects exit 3 and `providerEffect` equal to `not_attempted`. Only the operator can stop the runtime. The script cleans up temporary files on exit. A few seconds without output during the pipe timeout test is expected.

If readiness fails, check that loopback sockets are permitted and the temporary directory is writable. For a signature mismatch, stop and confirm the expected version, target, commit and key with the release owner. Never substitute the key from the download. Report the failing step and exit code privately. Keep tokens, environment dumps, raw receipts and provider data out of feedback.

## Integrate an app

For a running loopback instance, give the app its own token file and an existing receipt ID belonging to that app. Run from the checkout. The [Python client](../sdk/python/pul_client.py) uses the standard library.

```sh
PYTHONPATH=sdk/python python3 - <<'PY'
import os
from pathlib import Path
from pul_client import Client
token = Path(os.environ["PUL_APP_TOKEN_FILE"]).read_text().strip()
client = Client("http://127.0.0.1:8080", os.environ["PUL_APP_ID"], token)
result = client.execution(os.environ["PUL_RECEIPT_ID"])
print(result.status)
PY
```

Use [Go](../sdk/go) or [TypeScript](../sdk/typescript) for the same scoped contract. Reconcile uncertain writes by receipt before retrying. See [REST and SDK semantics](PUL_NEXT_F16_REST_SDK.md).

## Build and verify

On a disposable Linux amd64 builder use the exact Go version from go.mod, Git, Python 3.10+, Docker and dpkg. Use a clean checkout. The job builds a local image tagged `pul:f22-ci`. Reserve that tag for the exercise.

```sh
out="$(mktemp -d)/dist"
commit="$(git rev-parse HEAD)"
python3 scripts/release/f22-build.py --out "$out" --commit "$commit" --version 0.0.0-f22-ci
```

The builder checks Go modules and compares full rebuilds of binaries and ZIPs for Linux and macOS on amd64 and arm64, plus Windows amd64. This measures repeatability on one builder. The inherited vulnerability scan runs separately. Each ZIP includes a CycloneDX 1.6 inventory of linked Go modules and Go version, build metadata, notices and the catalogue. The custom provenance record binds binary and inventory hashes to the source revision and target. Independent builder attestation remains open.

Verify an archive offline with an independently trusted verifier and pinned public key. Supply the expected values from a trusted release record. The CI key only demonstrates the protocol.

```sh
"$VERIFIER" release verify "$VERSION" "$COMMIT" "$TARGET" "$ZIP" "$ZIP.sig.json" "$PINNED_KEY"
```

The Linux amd64 packaging test verifies a private snapshot before repackaging. It installs Debian revision 1, upgrades to 2, rolls back to 1 and purges under a temporary root. Both revisions carry the same binary. The test checks file preservation and runs the offline exercise after each installation. It does not qualify database migrations between product versions. Never install these user-owned test packages system-wide.

The scratch image contains the verified files, runs as UID 65532 and tests init without network access on a read-only root with ephemeral writable state. It has no CA store for live providers. Production distribution still requires rights and dependency notice review, trusted key provisioning and rotation, native package testing, registry signatures and publication review. Retain the ACI licence and third-party notices.

## Run a private pilot

Invite developers individually. Explain the exercise, the seven-day observation period and the option to withdraw. Ask permission before recording anything. Participation is optional. There is no automatic telemetry. Keep a single final observation per consenting participant outside the checkout. Remove withdrawals before aggregation and delete individual observations after review.

| Field | Meaning |
| --- | --- |
| consent | Boolean true only after explicit opt-in |
| installed | Verified binary installed successfully |
| activated | Offline exercise completed successfully |
| seconds | Whole seconds to activation, or null if incomplete |
| returned | Developer independently repeated use within seven days after activation |
| paid | Confirmed payment attributable to this participant, counted once per transaction |
| feedback | Main friction selected by the developer from none, install, docs, integration, trust or pricing |

Use JSON booleans for installed, activated, returned and paid. Ask which step took longest and whether the developer would use PUL for a second integration. Record only the selected category. Exclude names, contact details, identifiers and free text. Deduplicate manually before export. Process one JSON object per line locally.

```sh
python3 scripts/release/cohort.py < "$PRIVATE_OBSERVATIONS"
```

Activation rate divides completions by all consenting participants, including failed installs. The five-minute count includes completions up to 300 seconds. Report repeat use only for cohorts with a full seven-day window. An empty cohort has an undefined activation rate. Payment count excludes verbal interest, trials and CI activity. Reconcile payments separately against billing records before making commercial claims. Suppress small cohort breakdowns that could identify participants.
