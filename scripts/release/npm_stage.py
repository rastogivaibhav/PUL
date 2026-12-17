"""Stage the exact qualified public PUL preview, never approve or publish it.

The protected workflow validates the preparation run and immutable native source.
This module validates all candidate tarballs before any registry mutation.
"""
import argparse
import base64
import hashlib
import json
import os
from pathlib import Path
import re
import subprocess
import tarfile

VERSION = "0.22.0-preview.1"
OWNER = "rastogivaibhav"
SCOPE = "@"+OWNER
TARGETS = {"linux-amd64":"linux-x64","linux-arm64":"linux-arm64",
           "darwin-amd64":"darwin-x64","darwin-arm64":"darwin-arm64",
           "windows-amd64":"win32-x64"}
NAMES = {t:SCOPE+"/cli-"+suffix for t,suffix in TARGETS.items()}
NAMES["launcher"] = SCOPE+"/cli"
REGISTRY = "https://registry.npmjs.org/"

def require(ok, reason):
    if not ok:
        raise ValueError(reason)

def digest(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()

def integrity(path):
    return "sha512-"+base64.b64encode(hashlib.sha512(path.read_bytes()).digest()).decode("ascii")

def validate(root, commit):
    require(re.fullmatch(r"[0-9a-f]{40}",commit),"invalid source commit")
    index=json.loads((root/"npm-fixture.json").read_bytes())
    require(index["private"] is False and index["version"]==VERSION and index["commit"]==commit,"not the qualified public candidate")
    rows=index["packages"]
    require(len(rows)==6 and {r["target"] for r in rows}==set(NAMES),"wrong package targets")
    result={}
    for row in rows:
        target=row["target"]
        name=NAMES[target]
        filename=name[1:].replace("/","-")+"-"+VERSION+".tgz"
        require(row["name"]==name and row["file"]==filename,"unexpected package identity")
        path=root/filename
        require(path.is_file() and not path.is_symlink() and path.stat().st_size<=128<<20,"unsafe tarball")
        require(digest(path)==row["sha256"],"tarball checksum mismatch")
        with tarfile.open(path,"r:gz") as tar:
            members=tar.getmembers()
            require(len(members)<=32 and len({m.name for m in members})==len(members),"unsafe package members")
            require(all(m.isfile() and re.fullmatch(r"package/[A-Za-z0-9_.-]+",m.name) and m.size<=128<<20 for m in members),"unsafe package entries")
            require(sum(m.size for m in members)<=128<<20,"oversized package")
            def read(n):
                return tar.extractfile("package/"+n).read()
            meta=json.loads(read("package.json"))
            require(meta["name"]==name and meta["version"]==VERSION and meta["private"] is False,"manifest identity mismatch")
            require(not meta.get("scripts") and not meta.get("publishConfig") and not meta.get("dependencies"),"unexpected package behaviour")
            require(meta["repository"]["url"]=="https://github.com/rastogivaibhav/PUL.git","wrong repository")
            if target=="launcher":
                require(meta["bin"]=={"pul":"cli.cjs"} and meta["optionalDependencies"]=={NAMES[t]:VERSION for t in TARGETS},"wrong launcher dependency pins")
                pins=json.loads(read("pins.json"))
                require(pins["version"]==VERSION and pins["commit"]==commit and set(pins["targets"])==set(TARGETS),"wrong dispatcher identity")
                require({m.name for m in members}=={"package/"+n for n in ("package.json","cli.cjs","pins.json","LICENSE","README.md")},"unexpected launcher files")
            else:
                os_name,cpu=TARGETS[target].rsplit("-",1)
                require(meta["os"]==[os_name] and meta["cpu"]==[cpu] and not meta.get("bin") and not meta.get("optionalDependencies"),"wrong platform metadata")
                require(json.loads(read("release.json"))==dict(version=VERSION,commit=commit,target=target),"wrong native identity")
                exe="pul.exe" if os_name=="win32" else "pul"
                proof=json.loads(read("provenance.json"))
                for key,n in (("sha256",exe),("sbomSHA256","sbom.cdx.json"),("noticesSHA256","LINKED-LICENSES.txt"),("licenceInventorySHA256","linked-licenses.json")):
                    require(hashlib.sha256(read(n)).hexdigest()==proof[key],"native evidence mismatch")
                require({m.name for m in members}=={"package/"+n for n in ("package.json",exe,"release.json","README.md","THIRD_PARTY_NOTICES.md","LICENSE","sbom.cdx.json","provenance.json","f09_smoke.py","INSTALL.md","LINKED-LICENSES.txt","linked-licenses.json")},"unexpected native files")
        result[target]=path
    require({p.name for p in root.iterdir()}=={"npm-fixture.json"}|{p.name for p in result.values()},"unexpected candidate files")
    # Bind every dispatched platform member to the exact launcher pin.
    with tarfile.open(result["launcher"],"r:gz") as tar:
        pins=json.load(tar.extractfile("package/pins.json"))["targets"]
    for target in TARGETS:
        with tarfile.open(result[target],"r:gz") as tar:
            expected={m.name.removeprefix("package/"):hashlib.sha256(tar.extractfile(m).read()).hexdigest() for m in tar.getmembers() if m.name!="package/package.json"}
        require(pins[target]=={"name":NAMES[target],"files":expected},"dispatcher pin mismatch")
    return result

def npm(*args, anonymous=False):
    env=os.environ.copy()
    if anonymous:
        env.pop("NODE_AUTH_TOKEN",None)
        env.pop("NPM_TOKEN",None)
        env["NPM_CONFIG_USERCONFIG"]=os.devnull
        env["NPM_CONFIG_GLOBALCONFIG"]=os.devnull
    return subprocess.run(["npm",*args,"--registry",REGISTRY,"--ignore-scripts"],env=env,
                          check=True,capture_output=True,text=True,timeout=180).stdout.strip()

def stage(root, commit, phase, call=npm):
    paths=validate(root,commit)
    require(phase in ("platforms","launcher"),"invalid staging phase")
    require(call("whoami")==OWNER,"wrong authenticated npm owner")
    if phase=="launcher":
        for target in TARGETS:
            actual=json.loads(call("view",NAMES[target]+"@"+VERSION,"dist.integrity","--json",anonymous=True))
            require(actual==integrity(paths[target]),"platform not approved or registry digest mismatch: "+target)
        selected=["launcher"]
    else:
        selected=list(TARGETS)
    # Do not mutate an existing package/version or dist-tag in this first-release path.
    # npm itself rejects already-staged versions; stop rather than overwrite or promote.
    for target in selected:
        try:
            output=call("view",NAMES[target],"versions","--json",anonymous=True)
        except subprocess.CalledProcessError as exc:
            try:
                error=json.loads(exc.stdout or "{}").get("error",{})
            except (ValueError,AttributeError):
                error={}
            require(error.get("code")=="E404","registry lookup failed; no staging")
        else:
            versions=json.loads(output)
            if isinstance(versions,str):
                versions=[versions]
            require(versions==["0.0.0-stage"],"package already exists; review ownership and version separately")
            owners=call("owner","ls",NAMES[target])
            require(any(line.split() and line.split()[0]==OWNER for line in owners.splitlines()),"existing placeholder ownership not verified")
    for target in selected:
        print("Staging",NAMES[target],VERSION,digest(paths[target]),flush=True)
        response=call("stage","publish",str(paths[target]),"--access","public","--tag","preview")
        print(response,flush=True)
    print("Staging submitted; owner must review and approve in npm with 2FA. No automatic promotion.")

if __name__=="__main__":
    p=argparse.ArgumentParser()
    p.add_argument("--candidate",required=True,type=Path)
    p.add_argument("--commit",required=True)
    p.add_argument("--phase",required=True,choices=("platforms","launcher"))
    p.add_argument("--validate-only",action="store_true")
    a=p.parse_args()
    if a.validate_only:
        validate(a.candidate.resolve(),a.commit)
    else:
        stage(a.candidate.resolve(),a.commit,a.phase)
