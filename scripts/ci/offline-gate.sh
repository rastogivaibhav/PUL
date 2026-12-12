#!/usr/bin/env bash
set -euo pipefail
umask 077
case "${PUL_CI_MODE:-}" in mock|replay) ;; *) echo 'Explicit mock or replay required' >&2; exit 2;; esac
[[ "${RUNNER_OS:-}" == Linux ]] || { echo 'Linux runner required' >&2; exit 2; }
root="$(realpath -e -- "$GITHUB_WORKSPACE")"
[[ -n "${PUL_CI_FIXTURES:-}" && "$PUL_CI_FIXTURES" != /* ]] || exit 2
fixture="$(realpath -e -- "$root/$PUL_CI_FIXTURES")"
[[ "$fixture" == "$root/"* && -f "$fixture" ]] || exit 2
tmp="$(mktemp -d)"
trap 'rm -rf -- "$tmp"' EXIT
mkdir "$tmp/home"
(cd "$GITHUB_ACTION_PATH"; go build -mod=readonly -o "$tmp/pul" ./cmd/pul)
# Build may access dependency mirrors; execution is network-isolated and starts with an empty environment.
offline() {
  sudo -n unshare --net -- setpriv --reuid="$(id -u)" --regid="$(id -g)" --clear-groups -- env -i PATH=/usr/bin:/bin HOME="$tmp/home" bash -ec 'test -z "$(ip route show)"; test "$(ip -o link show | wc -l)" -eq 1; test -z "$(ip -o link show up)"; test -z "${PUL_CI_CANARY:-}${GITHUB_TOKEN:-}${PUL_SECRETS:-}"; exec "$@"' bash "$tmp/pul" "$@"
}
offline fixture validate "$fixture" > "$tmp/validation.json" 2>/dev/null || { echo 'Fixture validation failed' >&2; exit 2; }
set +e
offline test --mode "$PUL_CI_MODE" --fixtures "$fixture" > "$tmp/result.json" 2>/dev/null
rc=$?
set -e
python3 - "$tmp/result.json" "$PUL_CI_MODE" "$rc" <<'PY'
import json, os, sys
try:
    with open(sys.argv[1]) as f:
        r = json.load(f)
    assert set(r) == {"mode", "passed", "failed", "simulated"}
    assert r["mode"] == sys.argv[2] and r["simulated"] is True
    assert all(type(r[k]) is int and 0 <= r[k] <= 512 for k in ("passed", "failed"))
    assert 0 < r["passed"] + r["failed"] <= 512
    assert (int(sys.argv[3]) == 0 and r["failed"] == 0) or (int(sys.argv[3]) == 5 and r["failed"] > 0)
except (OSError, ValueError, AssertionError, KeyError, TypeError):
    sys.exit("PUL gate failed: missing or invalid result")
with open(os.environ["GITHUB_OUTPUT"], "a") as f:
    f.write("passed=%d\nfailed=%d\n" % (r["passed"], r["failed"]))
with open(os.environ["GITHUB_STEP_SUMMARY"], "a") as f:
    f.write("### PUL synthetic gate\nMode: %s; passed: %d; failed: %d. No live provider effect.\n" % (r["mode"], r["passed"], r["failed"]))
audit_dir = os.environ["RUNNER_TEMP"]
import tempfile
with tempfile.NamedTemporaryFile(mode="w", dir=audit_dir, prefix="pul-audit-", suffix=".json", delete=False) as audit:
    json.dump(dict(r, schemaVersion=1, providerEffect="none_simulated"), audit, sort_keys=True)
with open(os.environ["GITHUB_OUTPUT"], "a") as f:
    f.write("audit_path=%s\n" % audit.name)
print(json.dumps(r, sort_keys=True))
expected = os.environ.get("PUL_CI_EXPECTED", "")
if expected and (not expected.isascii() or not expected.isdecimal() or len(expected) > 3 or not 1 <= int(expected) <= 512 or r["passed"] != int(expected)):
    sys.exit("PUL gate failed: runtime assertion count mismatch")
sys.exit(int(sys.argv[3]))
PY
