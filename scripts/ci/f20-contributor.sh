#!/usr/bin/env bash
set -euo pipefail
dir="$(mktemp -d)"
trap 'rm -rf "$dir"' EXIT
go build -o "$dir/pul" ./cmd/pul
# Empty ambient credential context: every contributor command is offline.
run() { env -i PATH="$PATH" HOME="$dir" "$dir/pul" "$@"; }
run openapi scaffold --out "$dir/spec.json"
run openapi validate "$dir/spec.json" --provider fixture > "$dir/validation.json"
run openapi generate "$dir/spec.json" --provider fixture --out "$dir/pul.manifest.json"
run openapi review "$dir/spec.json" --provider fixture > "$dir/review-plan.json"
digest="$(python3 - "$dir/review-plan.json" <<'PY'
import json,sys
p=json.load(open(sys.argv[1]))
assert p["authProfile"]=="operator_bound_bearer"
assert all(o["operation"]["executionMode"]=="catalog_only" for o in p["manifest"]["operations"])
print(p["reviewDigest"])
PY
)"
run openapi install "$dir/spec.json" --provider fixture --digest "$digest" --out "$dir/install.json"
run openapi docs "$dir/spec.json" --provider fixture --digest "$digest" --out "$dir/connector.md"
run openapi fixtures "$dir/spec.json" --provider fixture --digest "$digest" --out "$dir/fixtures.json" --app a --namespace synthetic
run openapi diff "$dir/spec.json" "$dir/spec.json" --provider fixture > "$dir/diff.json"
python3 - "$dir" <<'PY'
import json,sys,pathlib
d=pathlib.Path(sys.argv[1])
assert json.loads((d/"validation.json").read_text())["operations"]==1
assert json.loads((d/"diff.json").read_text())["reviewRequired"] is False
assert "api.fixture.getitem" in (d/"connector.md").read_text()
f=json.loads((d/"fixtures.json").read_text())
assert len(f)==1 and f[0]["source"]=="synthetic" and f[0]["sanitized"]
PY
if run openapi generate "$dir/spec.json" --provider fixture --out "$dir/pul.manifest.json" >/dev/null 2>&1; then
  echo "unexpected output overwrite"; exit 1
fi
echo "F20 contributor CLI conformance passed"
