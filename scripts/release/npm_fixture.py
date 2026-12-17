"""Package native archives without install scripts or registry publication.

The CLI remains fixture-only. The public entry point is npm_public.py, which
requires an immutable, attested, already published native release and strict rights review.
"""
import argparse
import hashlib
import json
import os
from pathlib import Path
import re
import shutil
import subprocess
import tempfile
import zipfile

ROOT = Path(__file__).resolve().parents[2]
VERSION = "0.0.0-f22-ci"
TARGETS = {"linux-amd64":("linux","x64"),"linux-arm64":("linux","arm64"),
           "darwin-amd64":("darwin","x64"),"darwin-arm64":("darwin","arm64"),
           "windows-amd64":("win32","x64")}
COMMON = {"release.json","README.md","THIRD_PARTY_NOTICES.md","LICENSE",
          "sbom.cdx.json","provenance.json","f09_smoke.py","INSTALL.md",
          "LINKED-LICENSES.txt","linked-licenses.json"}

def sha(raw):
    return hashlib.sha256(raw).hexdigest()

def require(ok, message):
    if not ok:
        raise ValueError(message)

def write_json(path, data):
    path.write_text(json.dumps(data,sort_keys=True,indent=2)+"\n",encoding="utf-8")

def pack(folder, out):
    meta=json.loads((folder/"package.json").read_text())
    env=dict(os.environ, npm_config_offline="true", npm_config_ignore_scripts="true",
             npm_config_audit="false", npm_config_fund="false")
    result=subprocess.check_output(["npm","pack","--offline","--ignore-scripts","--json",
                                   "--pack-destination",str(out)],cwd=folder,env=env,text=True)
    row=json.loads(result)[0]
    require(row["name"]==meta["name"] and row["version"]==meta["version"],"unexpected pack identity")
    return row["filename"]

def build(zips, manifest_path, commit, out, *, version=VERSION, scope="pul-dev", private=True):
    require(re.fullmatch(r"[a-z0-9][a-z0-9_-]{0,63}",scope),"invalid npm scope")
    require((private and version==VERSION) or (not private and version=="0.22.0-preview.1"),"invalid distribution version")
    repository={"type":"git","url":"https://github.com/rastogivaibhav/PUL.git"}
    require(re.fullmatch(r"[0-9a-f]{40}",commit),"invalid commit")
    manifest=json.loads(manifest_path.read_bytes())
    require(manifest["version"]==version and manifest["commit"]==commit,"wrong native release identity")
    require(len(manifest["artifacts"])==len(TARGETS),"wrong platform count")
    require(not out.exists(),"output exists")
    out.mkdir(parents=True)
    pins={"version":version,"commit":commit,"targets":{}}
    packages=[]
    with tempfile.TemporaryDirectory() as work:
        work=Path(work)
        for row in manifest["artifacts"]:
            target=row["target"]
            require(target in TARGETS and target not in pins["targets"],"duplicate or unknown target")
            os_name,cpu=TARGETS[target]
            name="@"+scope+"/cli-"+os_name+"-"+cpu
            exe="pul.exe" if os_name=="win32" else "pul"
            archive=zips/f"pul-{version}-{target}.zip"
            require(row["name"]==archive.name,"unexpected archive name")
            require(archive.stat().st_size<=128<<20 and sha(archive.read_bytes())==row["sha256"],"archive digest mismatch")
            folder=work/target
            folder.mkdir()
            with zipfile.ZipFile(archive) as z:
                members=z.infolist()
                expected=COMMON|{exe}
                require(len(members)==len(expected) and {m.filename for m in members}==expected,"unexpected archive members")
                require(all(m.compress_type==zipfile.ZIP_STORED and m.file_size<=128<<20 for m in members),"unexpected archive encoding")
                data={m.filename:z.read(m) for m in members}
            require(json.loads(data["release.json"])==dict(version=version,commit=commit,target=target),"release identity mismatch")
            proof=json.loads(data["provenance.json"])
            require(proof==row["provenance"],"provenance mismatch")
            for field,filename in (("sha256",exe),("sbomSHA256","sbom.cdx.json"),
                                   ("noticesSHA256","LINKED-LICENSES.txt"),("licenceInventorySHA256","linked-licenses.json")):
                require(sha(data[filename])==proof[field],"evidence digest mismatch: "+filename)
            for filename,raw in data.items():
                (folder/filename).write_bytes(raw)
            (folder/exe).chmod(0o755)
            write_json(folder/"package.json",dict(name=name,version=version,private=private,license="MIT",repository=repository,
                      description="PUL native CI fixture; not for redistribution" if private else "PUL native integration runtime; bundled third-party notices apply",
                      os=[os_name],cpu=[cpu],files=sorted(expected),engines={"node":">=20"}))
            pins["targets"][target]={"name":name,"files":{n:sha(b) for n,b in sorted(data.items())}}
            packages.append({"target":target,"file":pack(folder,out),"name":name})
        require(set(pins["targets"])==set(TARGETS),"missing target")
        wrapper=work/"cli"
        wrapper.mkdir()
        shutil.copyfile(ROOT/"scripts/release/npm-launcher.cjs",wrapper/"cli.cjs")
        (wrapper/"cli.cjs").chmod(0o755)
        shutil.copyfile(ROOT/"LICENSE",wrapper/"LICENSE")
        (wrapper/"README.md").write_text("Private PUL distribution qualification fixture. Do not publish.\n" if private else "PUL native integration runtime preview. Run pul version after installation. See https://github.com/rastogivaibhav/PUL for scoped setup and release evidence.\n",encoding="utf-8")
        write_json(wrapper/"pins.json",pins)
        write_json(wrapper/"package.json",dict(name="@"+scope+"/cli",version=version,private=private,license="MIT",repository=repository,
                   description="PUL native CLI dispatch fixture" if private else "PUL standalone governed integration runtime",bin={"pul":"cli.cjs"},
                   optionalDependencies={p["name"]:version for p in packages},
                   files=["cli.cjs","pins.json","LICENSE","README.md"],engines={"node":">=20"}))
        packages.append({"target":"launcher","name":"@"+scope+"/cli","file":pack(wrapper,out)})
    write_json(out/"npm-fixture.json",dict(version=version,commit=commit,private=private,
        packages=[dict(p,sha256=sha((out/p["file"]).read_bytes())) for p in packages]))
    print("PUL npm packaging: five platform packages and one dispatcher; no publication")

if __name__=="__main__":
    p=argparse.ArgumentParser()
    p.add_argument("--zips",required=True,type=Path)
    p.add_argument("--manifest",required=True,type=Path)
    p.add_argument("--commit",required=True)
    p.add_argument("--out",required=True,type=Path)
    p.add_argument("--scope",default="pul-dev")
    a=p.parse_args()
    build(a.zips.resolve(),a.manifest.resolve(),a.commit,a.out.resolve(),scope=a.scope)
