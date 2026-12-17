"""Verify the exact assets without publishing any fixture."""
import hashlib
import json
from pathlib import Path
import re
import subprocess
import sys
import tempfile
import zipfile

root = Path(__file__).resolve().parents[2]
workflow = (root/".github/workflows/f22-preview.yml").read_text()
assert "workflow_dispatch:" in workflow and "inputs.commit == github.sha" in workflow
assert "pull_request" not in workflow and "write" not in workflow
assert "--modules --strict" in workflow and "needs: qualify" in workflow
for path in ("f22-preview.yml", "f00-f22-acceptance.yml"):
    for action in re.findall(r"uses:\s*(\S+)", (root/".github/workflows"/path).read_text()):
        assert action.startswith("./") or re.fullmatch(r"[^@]+@[0-9a-f]{40}", action), action

if len(sys.argv) == 1:
    sys.exit(0)

out = Path(sys.argv[1])
commit = subprocess.check_output(["git", "rev-parse", "HEAD"], cwd=root, text=True).strip()
manifest = json.loads((out/"manifest.json").read_bytes())
assert manifest["commit"] == commit and manifest["version"] == "0.0.0-f22-ci"
sha = lambda data: hashlib.sha256(data).hexdigest()
assert sha((out/"install.py").read_bytes()) == manifest["installerSHA256"]
assert (out/"install.py").read_bytes() == (root/"scripts/release/install.py").read_bytes()
assert (out/"SHA256SUMS").read_text().splitlines() == [
    sha(p.read_bytes())+"  "+p.name for p in sorted(out.iterdir()) if p.name != "SHA256SUMS"]
targets = {"linux-amd64", "linux-arm64", "darwin-arm64", "darwin-amd64", "windows-amd64"}
for row in manifest["artifacts"]:
    target = row["target"]
    targets.remove(target)
    assert row["name"] == f"pul-{manifest['version']}-{target}.zip"
    path = out/row["name"]
    assert sha(path.read_bytes()) == row["sha256"]
    with zipfile.ZipFile(path) as z:
        assert json.loads(z.read("release.json")) == dict(commit=commit, version=manifest["version"], target=target)
        assert json.loads(z.read("provenance.json")) == row["provenance"]
        assert z.read("THIRD_PARTY_NOTICES.md") == (root/"THIRD_PARTY_NOTICES.md").read_bytes()
        expected = sorted(p.relative_to(root).as_posix() for p in (root/"pul-integrations").glob("*/pul.manifest.json"))
        assert sorted(n for n in z.namelist() if n.startswith("pul-integrations/")) == expected
        assert ("third_party/aci/LICENSE" in z.namelist()) == bool(expected)
        if expected:
            assert z.read("third_party/aci/LICENSE") == (root/"third_party/aci/LICENSE").read_bytes()
        assert z.read("LICENSE") == (root/"LICENSE").read_bytes()
        corpus = z.read("LINKED-LICENSES.txt")
        inventory = z.read("linked-licenses.json")
        proof = row["provenance"]
        assert proof["noticesSHA256"] == sha(corpus) and proof["licenceInventorySHA256"] == sha(inventory)
        licences = json.loads(inventory)
        assert licences["corpusSHA256"] == sha(corpus)
        bom = json.loads(z.read("sbom.cdx.json"))
        assert sorted((c["name"],c["version"]) for c in licences["components"]) == sorted((c["name"],c["version"]) for c in bom["components"])
        for component in licences["components"]:
            assert component["files"]
            if component["name"] == "Go":
                sys.path.insert(0,str(root/"scripts/release"))
                from source_notices import go_notices
                goroot=Path(subprocess.check_output(["go","env","GOROOT"],text=True).strip())
                expected_go=dict(go_notices(root,goroot,component["version"]))
                actual_go={f["path"]:corpus[f["offset"]:f["offset"]+f["bytes"]]
                           for f in component["files"] if f["path"].startswith("PUL-source-notices/")}
                assert actual_go==expected_go and len(actual_go)==24
            if component["name"] in {"modernc.org/libc", "modernc.org/sqlite"} and component["version"] in {"v1.80.1", "v1.64.0"}:
                module_dir = Path(subprocess.check_output(["go","list","-mod=readonly","-m","-f","{{.Dir}}",component["name"]],cwd=root,text=True).strip())
                required = {"LICENSE", "LICENSE-3RD-PARTY.md"}
                if component["name"] == "modernc.org/sqlite":
                    required.add("LICENSE-SQLITE")
                by_path = {f["path"]:f for f in component["files"]}
                assert required <= by_path.keys()
                for name in required:
                    f = by_path[name]
                    assert corpus[f["offset"]:f["offset"]+f["bytes"]] == (module_dir/name).read_bytes()
            if component["name"] == "go.yaml.in/yaml/v3":
                supplement = [f for f in component["files"] if f["path"] == "PUL-supplemental/Apache-2.0.txt"]
                assert len(supplement) == 1
                f = supplement[0]
                assert corpus[f["offset"]:f["offset"]+f["bytes"]] == (root/"third_party/apache/LICENSE-2.0.txt").read_bytes()
                assert {"LICENSE", "NOTICE"} <= {f["path"] for f in component["files"]}
            for f in component["files"]:
                assert f["offset"] >= 0 and f["bytes"] >= 0 and f["offset"] + f["bytes"] <= len(corpus)
                assert sha(corpus[f["offset"]:f["offset"]+f["bytes"]]) == f["sha256"]
        assert z.read("INSTALL.md") == (root/"docs/F22_PREVIEW.md").read_bytes()
        assert z.read("f09_smoke.py") == (root/"tests/cli/f09_smoke.py").read_bytes()
    print(target, row["sha256"])
assert not targets

# Exercise the exact public-asset staging logic with the qualified CI fixture;
# no release token, tag, signing identity or external upload is involved.
with tempfile.TemporaryDirectory() as tmp:
    staged=Path(tmp)/"public"
    subprocess.run([sys.executable,"-B",root/"scripts/release/prepare_public.py",out,staged,commit,"--ci-fixture"],check=True)
    names={p.name for p in staged.iterdir()}
    expected={"install.py","manifest.json","SHA256SUMS"}
    for row in manifest["artifacts"]:
        expected.add(row["name"])
        stem=row["name"].removesuffix(".zip")
        expected.update({stem+".sbom.cdx.json",stem+".provenance.json"})
        assert (staged/row["name"]).read_bytes()==(out/row["name"]).read_bytes()
    assert names==expected and len(names)==18
    assert (staged/"SHA256SUMS").read_text().splitlines()==[sha(p.read_bytes())+"  "+p.name for p in sorted(staged.iterdir()) if p.name!="SHA256SUMS"]
    rejected=Path(tmp)/"wrong-version"
    result=subprocess.run([sys.executable,"-B",root/"scripts/release/prepare_public.py",out,rejected,commit],capture_output=True)
    assert result.returncode!=0 and not rejected.exists()
