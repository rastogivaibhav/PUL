"""Contract for a developer starting with no PUL installation."""
from pathlib import Path
import json
import subprocess
import sys

root = Path(__file__).resolve().parents[2]
readme = (root/"README.md").read_text(encoding="utf-8")
example = (root/"examples/acos/README.md").read_text()
assert "PR #26" in readme and "preview" in readme.lower()
assert "--operator-token-file" in readme and "PUL_ADMIN_TOKEN_FILE" in readme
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
