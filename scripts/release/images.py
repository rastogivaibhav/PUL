"""Local image lifecycle. No registry or real signing material."""
from pathlib import Path
import os
import subprocess
import sys
from trust import digest, fingerprint, generate, sign, verify


def qualify(root, work, context, arch, commit, version, workflow):
    def docker(*args):
        subprocess.run(["docker", *args], check=True)
    image = "pul:f22-ci" if arch == "amd64" else "pul:f22-arm64"
    key = generate(work/("temporary-"+arch),os.urandom(32).hex().encode())
    pin = fingerprint(key.public_key())
    sbom = context/"usr/share/pul/sbom.cdx.json"
    binary = context/"usr/bin/pul"
    subprocess.run(["go","run","golang.org/x/vuln/cmd/govulncheck@v1.11.0",
                    "-mode=binary",binary],cwd=root,check=True)
    releases = {}
    for revision in (1,2,1):
        if revision not in releases:
            docker("build","--network=none","--platform","linux/"+arch,"--label",
                   "pul.revision="+str(revision),"-t",image,"-f",root/"scripts/release/Dockerfile",context)
            archive = work/(arch+str(revision)+".tar")
            docker("save","-o",archive,image)
            docker("image","rm",image)
            expected = dict(commit=commit,version=version,target="linux-"+arch,
                            workflow=workflow,sequence=revision,sbom=digest(sbom))
            releases[revision] = archive, expected, sign(key,archive,expected)
        archive, expected, proof = releases[revision]
        verify(archive,proof,expected,pin,[])
        docker("load","-i",archive)
        subprocess.run([sys.executable,root/"tests/cli/f22_image.py",image,arch,str(revision)],check=True)
        docker("image","rm",image)
    if arch == "amd64":
        verify(archive,proof,expected,pin,[])
        docker("load","-i",archive)
