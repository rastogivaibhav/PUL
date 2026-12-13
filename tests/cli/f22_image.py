"""Acceptance for a locally loaded image, including arm64 through QEMU."""
import json
import subprocess
import sys
from pathlib import Path

image, arch, revision = sys.argv[1:]
config = json.loads(subprocess.check_output(["docker","image","inspect",image]))[0]
assert config["Architecture"] == arch and config["Os"] == "linux"
assert config["Config"]["User"] == "65532:65532"
assert config["Config"]["Healthcheck"]["Test"] == ["CMD","/usr/bin/pul","status"]
assert config["Config"]["Labels"]["pul.revision"] == revision
cmd = ["docker","run","--rm","--platform","linux/"+arch,"--network=none",
       "--cap-drop=ALL","--security-opt=no-new-privileges","--read-only",
       "--tmpfs","/work:uid=65532,gid=65532,mode=0700,size=64m"]
if arch == "arm64":
    cmd += ["--volume","/usr/bin/qemu-aarch64-static:/qemu:ro","--entrypoint","/qemu",
            image,"/usr/bin/pul"]
else:
    cmd.append(image)
subprocess.run(cmd+["init","--operator-token-file","/work/operator.token"],check=True,timeout=60)
if arch == "amd64":
    root = Path(__file__).resolve().parents[2]
    command = (root/"docs/F22_START.md").read_text().split("~~~docker-example\n")[1].split("\n~~~")[0]
    assert command == "python -B scripts/release/container_smoke.py"
    import os
    env = dict(os.environ, VERIFIED_IMAGE_ID=config["Id"])
    subprocess.run([sys.executable,*command.split()[1:]],env=env,check=True,timeout=120)
