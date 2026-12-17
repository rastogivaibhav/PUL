"""Prepare npm tarballs only from the immutable, attested public native release.

Never publish. Strict rights and the exact source identity are mandatory.
"""
import argparse
import json
import os
from pathlib import Path
import re
import subprocess
import sys
import tempfile

from npm_fixture import ROOT, build, require, sha

REPO="rastogivaibhav/PUL"
TAG="v0.22.0-preview.1"
VERSION=TAG[1:]

def run(*args, cwd=ROOT):
    return subprocess.check_output(args,cwd=cwd,text=True).strip()

def main():
    p=argparse.ArgumentParser()
    p.add_argument("--commit",required=True)
    p.add_argument("--scope",required=True)
    p.add_argument("--out",required=True,type=Path)
    a=p.parse_args()
    require(re.fullmatch(r"[0-9a-f]{40}",a.commit),"invalid commit")
    require(run("git","rev-parse","HEAD")==a.commit,"wrong checkout")
    require(not run("git","status","--porcelain","--untracked-files=all"),"dirty checkout")
    require(run("gh","api",f"repos/{REPO}/git/ref/tags/{TAG}","--jq",".object.sha")==a.commit,"wrong native tag")
    r=json.loads(run("gh","release","view",TAG,"--repo",REPO,"--json","isDraft,isImmutable,isPrerelease,assets"))
    require(not r["isDraft"] and r["isImmutable"] and r["isPrerelease"],"native release is not an immutable public preview")
    targets=("linux-amd64","linux-arm64","darwin-amd64","darwin-arm64","windows-amd64")
    expected={"manifest.json","SHA256SUMS","install.py"}|{f"pul-{VERSION}-{t}.{ext}" for t in targets for ext in ("zip","sbom.cdx.json","provenance.json")}
    require(len(r["assets"])==18 and {x["name"] for x in r["assets"]}==expected,"unexpected native release assets")
    subprocess.run(["go","mod","download"],cwd=ROOT,check=True)
    subprocess.run(["go","mod","verify"],cwd=ROOT,check=True)
    subprocess.run([sys.executable,"-B",str(ROOT/"scripts/release/licensing.py"),"--modules","--strict"],cwd=ROOT,check=True)
    with tempfile.TemporaryDirectory() as temp:
        d=Path(temp)
        subprocess.run(["gh","release","download",TAG,"--repo",REPO,"--dir",str(d)],check=True)
        require({x.name for x in d.iterdir()}==expected,"downloaded assets mismatch")
        for name in sorted(expected):
            subprocess.run(["gh","attestation","verify",str(d/name),"--repo",REPO,
                "--signer-workflow",REPO+"/.github/workflows/f22-publish.yml",
                "--source-digest",a.commit,"--source-ref","refs/heads/main","--deny-self-hosted-runners"],check=True)
        require((d/"SHA256SUMS").read_text().splitlines()==[
            sha((d/name).read_bytes())+"  "+name for name in sorted(expected-{"SHA256SUMS"})],"native checksum list mismatch")
        build(d,d/"manifest.json",a.commit,a.out.resolve(),version=VERSION,scope=a.scope,private=False)

if __name__=="__main__":
    main()
