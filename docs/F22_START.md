# First governed operation

Use Python 3.10+ and a trusted checkout. On Linux, macOS or Windows obtain the ZIP and detached signature through the approved pilot channel. No public download exists. Use a disposable account and a dedicated empty installation path outside the repository. Close PUL before upgrades.

Set ARCHIVE and PROOF to those file paths. Independently provision VERIFIER (trusted PUL executable), PUBLIC (release public key file), PIN (SHA-256 hex of that encoded file), VERSION and COMMIT from the current approved release record. Set PREFIX to a private application directory with an existing parent. Use absolute paths. Never install a withdrawn release. The installer requires a separately refreshed pin and approved version for rollback.

~~~text
python -B scripts/release/native.py
~~~

This checks the signature before installation, starts a temporary loopback runtime, creates an app and tests a denied ONS request through the CLI and Python SDK. Expect the native smoke PASS message. A denial without a provider attempt is intentional. A failure after verification may leave the installed application in PREFIX. Keep user data outside it. Run the same installer with the uninstall argument to remove the managed directory only.

For Docker use the separately verified local image archive described in the distribution guide. The scratch image has no Python interpreter. Run the exercise on the host for SDK coverage.
