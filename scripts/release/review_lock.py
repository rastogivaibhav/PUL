"""Verify the exact reviewed notice set, never infer approval from licence keywords."""
import hashlib
import json
from pathlib import Path
from package_notices import NOTICE, go
from source_notices import go_notices
import os

ROOT=Path(__file__).resolve().parents[2]

def review(module,version):
    policy=json.loads((ROOT/"scripts/release/native-licence-review.json").read_text())
    row=policy["components"].get(module+"@"+version)
    if not row:
        return "blocked","No reviewed exact module version"
    env={k:v for k,v in os.environ.items() if not k.startswith(("GO","PUL_"))}
    env.update(GOTOOLCHAIN="local",GOENV="off",GOWORK="off",GOFLAGS="",CGO_ENABLED="0")
    if module=="Go":
        if go("env","GOVERSION",root=ROOT,env=env)!=version:
            return "blocked","Toolchain identity mismatch"
        base=Path(go("env","GOROOT",root=ROOT,env=env))
    else:
        info=json.loads(go("list","-mod=readonly","-m","-json",module,root=ROOT,env=env))
        if info.get("Path")!=module or info.get("Version")!=version or "Replace" in info:
            return "blocked","Module identity mismatch"
        base=Path(info["Dir"])
    base=base.resolve(strict=True)
    rows=[]
    for p in base.rglob("*"):
        if not NOTICE.match(p.name) or not p.is_file() or p.is_symlink():
            continue
        if not p.resolve().is_relative_to(base) or p.stat().st_size>2<<20:
            return "blocked","Unsafe notice source"
        rows.append((p.relative_to(base).as_posix(),hashlib.sha256(p.read_bytes()).hexdigest()))
    actual=hashlib.sha256("".join(p+"\t"+h+"\n" for p,h in sorted(rows)).encode()).hexdigest()
    if not rows or actual!=row["noticeSetSHA256"]:
        return "blocked","Notice set changed; re-review required"
    if module=="Go" and row["decision"]=="approved":
        if len(list(go_notices(ROOT,base,version)))!=24:
            return "blocked","Incomplete Go source notices"
    return row["decision"],row["reason"]
