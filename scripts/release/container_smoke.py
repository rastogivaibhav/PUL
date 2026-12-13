"""Exercise an already verified Linux amd64 image on an isolated Docker daemon."""
import json
import os
import re
import secrets
import subprocess
import time

image = os.environ["VERIFIED_IMAGE_ID"]
if not re.fullmatch("sha256:[0-9a-f]{64}",image):
    raise SystemExit("expected verified Docker image ID")
env = dict(os.environ, PUL_ADMIN_TOKEN="pul_"+secrets.token_hex(32))
container = subprocess.check_output([
    "docker","run","--pull=never","--detach","--read-only","--network=none",
    "--cap-drop=ALL","--security-opt=no-new-privileges","--env","PUL_ADMIN_TOKEN",
    "--env","PUL_URL=http://127.0.0.1:8080","--health-interval=2s",
    "--tmpfs","/work:uid=65532,gid=65532,mode=0700,size=64m",
    image,"start","127.0.0.1:8080"],env=env,text=True).strip()
try:
    deadline = time.monotonic()+40
    while time.monotonic()<deadline:
        status = subprocess.check_output(["docker","inspect","--format",
                                          "{{.State.Health.Status}}",container],text=True).strip()
        if status == "healthy":
            break
        time.sleep(1)
    else:
        raise RuntimeError("image health check failed")
    subprocess.run(["docker","exec",container,"/usr/bin/pul","app","register","smoke",
                    "--token-file","/work/app.token"],check=True,capture_output=True,timeout=15)
    denied = subprocess.run(["docker","exec","-e","PUL_ADMIN_TOKEN=",
                             "-e","PUL_APP_TOKEN_FILE=/work/app.token",container,"/usr/bin/pul",
                             "run","economics.ons.datasets","--app","app_smoke"],
                            capture_output=True,timeout=15)
    if denied.returncode != 3 or json.loads(denied.stdout)["providerEffect"] != "not_attempted":
        raise RuntimeError("expected a governed denial before dispatch")
    print("Docker health and governed denial passed")
finally:
    subprocess.run(["docker","rm","--force",container],check=True,stdout=subprocess.DEVNULL)
