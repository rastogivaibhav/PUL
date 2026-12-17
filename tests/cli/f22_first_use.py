"""Contract for a developer starting with no PUL installation."""
from pathlib import Path
import json
import subprocess
import sys

root = Path(__file__).resolve().parents[2]
readme = (root/"README.md").read_text(encoding="utf-8")
example = (root/"examples/acos/README.md").read_text()
guide = (root/"docs/AGENT_INTEGRATION.md").read_text(encoding="utf-8")
assert "source preview" in readme.lower()
assert "Public binary downloads and package registries are not yet available" in readme
assert "python -B tests/cli/f09_smoke.py ./pul-preview --sdk" in readme
assert "docs/AGENT_INTEGRATION.md" in readme and "examples/acos/README.md" in readme
assert 'pul init --operator-token-file "$PWD/operator.token"' in guide
assert 'PUL_ADMIN_TOKEN_FILE="$PWD/operator.token" pul start 127.0.0.1:8080' in guide
assert 'pul app register harness --token-file "$PWD/harness.token"' in guide
assert "pul app register acos --token-file" in example
assert "pul app grant app_acos repo.github.create_issue --approval-required" in example
assert "github:work" in example
assert json.loads((root/"examples/acos/github-defect.json").read_text())["repo"]=="AgenticCommerceOS"
for line in (root/"docs/F22_START.md").read_text().splitlines():
    if line.startswith("python -B "):
        assert (root/line.split()[2]).is_file()
assert (root/"sdk/python/pyproject.toml").is_file()
if len(sys.argv)>1:
    subprocess.run([sys.executable,"-B",root/"scripts/release/consumer.py",*sys.argv[1:]],check=True)
