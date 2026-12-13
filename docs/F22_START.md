# First governed operation

**Public preview status.** There is no public F22 binary, SDK index entry or production signing key. For a source build follow the [README](../README.md). For an operator-supplied ZIP use the procedure below. The private CI exercise builds a pul-sdk wheel, installs it into a new virtual environment without index access and runs the same native installer with Go absent from PATH. The wheel exposes pul_client.Client for the local /v1 API.

The SDK exercise also checks receipt retrieval, grants an approval-required GitHub operation and confirms approval_connection_required when no connection is supplied. See the [manual ACOS instructions](../examples/acos/README.md).

Use Python 3.10+ and a trusted checkout. On Linux, macOS or Windows obtain the ZIP and detached signature through the approved pilot channel. No public download exists. Use a disposable account and a dedicated empty installation path outside the repository. Close PUL before upgrades.

Set ARCHIVE and PROOF to those file paths. Independently provision VERIFIER (trusted PUL executable), PUBLIC (release public key file), PIN (SHA-256 hex of that encoded file), VERSION and COMMIT from the current approved release record. Set PREFIX to a private application directory with an existing parent. Use absolute paths. Never install a withdrawn release. The installer requires a separately refreshed pin and approved version for rollback.

~~~text
python -B scripts/release/native.py
~~~

This checks the signature before installation, starts a temporary loopback runtime, creates an app and tests a denied ONS request through the CLI and Python SDK. Expect the native smoke PASS message. A denial without a provider attempt is intentional. A failure after verification may leave the installed application in PREFIX. Keep user data outside it. Run the same installer with the uninstall argument to remove the managed directory only.

For Linux amd64 Docker use the separately verified local archive in the [operator guide](F22_OPERATIONS.md). Load it on an isolated daemon and set VERIFIED_IMAGE_ID to the full immutable image ID from that archive. Run this command on the host.

~~~docker-example
python -B scripts/release/container_smoke.py
~~~

The exercise starts a read-only, network-isolated container, waits for a healthy runtime and checks a governed denial. It removes the container and its ephemeral profile afterwards. A disposable operator token is visible to daemon administrators during the test. Never use production credentials for this exercise.
