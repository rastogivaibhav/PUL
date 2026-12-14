"""Prepare only the explicitly approved native preview assets, never CI keys."""
import hashlib
import json
from pathlib import Path
import shutil
import sys
import zipfile

root, out=map(Path,sys.argv[1:3])
commit=sys.argv[3]
version="0.22.0-preview.1"
if len(sys.argv)==5 and sys.argv[4]=="--ci-fixture":
    version="0.0.0-f22-ci"
elif len(sys.argv)!=4:
    raise ValueError("invalid arguments")
targets={"linux-amd64","linux-arm64","darwin-amd64","darwin-arm64","windows-amd64"}
sha=lambda b:hashlib.sha256(b).hexdigest()
manifest=json.loads((root/"manifest.json").read_bytes())
assert manifest["version"]==version and manifest["commit"]==commit
out.mkdir(mode=0o700,exist_ok=False)
for row in manifest["artifacts"]:
    target=row["target"]
    targets.remove(target)
    name=f"pul-{version}-{target}.zip"
    assert row["name"]==name
    p=root/name
    assert sha(p.read_bytes())==row["sha256"]
    with zipfile.ZipFile(p) as z:
        names=set(z.namelist())
        assert not any(n.startswith(("pul-integrations/","third_party/aci/")) for n in names)
        assert json.loads(z.read("release.json"))==dict(version=version,commit=commit,target=target)
        proof=json.loads(z.read("provenance.json"))
        assert proof==row["provenance"]
        bom=z.read("sbom.cdx.json")
        notices=z.read("LINKED-LICENSES.txt")
        inv=z.read("linked-licenses.json")
        assert sha(bom)==proof["sbomSHA256"]
        assert sha(notices)==proof["noticesSHA256"]
        assert sha(inv)==proof["licenceInventorySHA256"]
        assert sha(z.read("pul.exe" if target.startswith("windows") else "pul"))==proof["sha256"]
        i=json.loads(inv)
        assert i["corpusSHA256"]==sha(notices)
        assert sorted((c["name"],c["version"]) for c in i["components"])==sorted((c["name"],c["version"]) for c in json.loads(bom)["components"])
        for component in i["components"]:
            assert component["files"]
            for entry in component["files"]:
                offset,size=entry["offset"],entry["bytes"]
                assert offset>=0 and size>0 and offset+size<=len(notices)
                assert sha(notices[offset:offset+size])==entry["sha256"]
        (out/f"pul-{version}-{target}.sbom.cdx.json").write_bytes(bom)
        (out/f"pul-{version}-{target}.provenance.json").write_bytes(z.read("provenance.json"))
    shutil.copyfile(p,out/name)
assert not targets
assert sha((root/"install.py").read_bytes())==manifest["installerSHA256"]
for name in ("install.py","manifest.json"):
    shutil.copyfile(root/name,out/name)
(out/"SHA256SUMS").write_text("".join(sha(p.read_bytes())+"  "+p.name+"\n" for p in sorted(out.iterdir())))
assert len(list(out.iterdir()))==18
