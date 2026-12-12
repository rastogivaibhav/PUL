# F15 offline CI gate

The root composite GitHub Action builds the checked-out PUL source and uses F13's fixture validator and actual offline runtime suite. Use an immutable reviewed action revision in consumers, with a workspace-relative synthetic catalogue and an explicit mock or replay mode. Linux hosted runners with sudo/unshare/setpriv are required; isolation failures fail the gate. Build-time Go dependency downloads are not offline. The fixture execution runs as the runner user in a separate network namespace with an empty credential environment. This is not a filesystem sandbox or protection against malicious repository code. Do not pass production data, credentials, or untrusted action revisions.

Example (from the PUL repository root):

```yaml
- uses: ./
  with:
    fixtures: tests/catalog.json
    mode: replay
```

Only aggregate counts and simulation status are printed; no raw fixture data or receipts are uploaded. Nonzero CLI exit and malformed summaries fail closed. Synthetic expected failures count as passed assertions, not live success. No live mode, auto-recording, deployment, or provider authentication. The action exposes an aggregate audit JSON path in runner temporary storage; the acceptance workflow uploads the bounded summary, not raw execution receipts. It checks empty credential environment, no active network links or routes, both modes, expected synthetic errors, recorded fixtures, traversal and live rejection. Optional expected_passed independently asserts the observed runtime count; a mismatch fails the action even when the runtime returns success. A Go regression test separately injects a wrong observed payload into the production assertion comparator and checks exit-code 5. Release binaries, JUnit and raw receipt export remain outside this scope.
