"""Measure F20 coverage against the official provider OpenAPI description.
No provider requests, no credentials, no installation. Projection is not full response equivalence.
"""
import copy
import hashlib
import json
import os
from pathlib import Path
import re
import subprocess
import sys
import tempfile

source, baseline, binary, output = map(Path, sys.argv[1:5])
provider = sys.argv[5]
raw = source.read_bytes()
spec = json.loads(raw)
old = json.loads(baseline.read_bytes())
env = {k:v for k,v in os.environ.items() if not k.startswith(("PUL_", "GITHUB_TOKEN", "GH_TOKEN"))}
methods = {"get","post","put","patch","delete","head","options"}
def canonical(path):
    return re.sub(r"\{[^}]+\}", "{}", path)
index = {}
for path, item in spec["paths"].items():
    for method in methods & item.keys():
        index.setdefault((method.upper(),canonical(path)), []).append((path,item,method))
def resolve(value, stack=()):
    if isinstance(value,list):
        return [resolve(x,stack) for x in value]
    if not isinstance(value,dict):
        return value
    if "$ref" in value:
        ref=value["$ref"]
        if len(value)!=1 or not ref.startswith("#/components/") or ref in stack:
            raise ValueError("unsupported reference")
        target=spec
        for key in ref[2:].split("/"):
            target=target[key.replace("~1","/").replace("~0","~")]
        return resolve(target,stack+(ref,))
    return {k:resolve(v,stack) for k,v in value.items()}

report = {"provider":provider,"source_sha256":hashlib.sha256(raw).hexdigest(),"source_bytes":len(raw),"catalogue_count":len(old["operations"]),"rows":[]}
with tempfile.TemporaryDirectory() as tmp:
    work=Path(tmp)
    def invoke(*args):
        return subprocess.run([binary.resolve(),*map(str,args)],cwd=work,env=env,text=True,capture_output=True,timeout=20)
    full=invoke("openapi","validate",source.resolve(),"--provider",provider)
    report["raw_spec_validation_exit"]=full.returncode
    for n,record in enumerate(old["operations"]):
        rest=record.get("rest") or {}
        row={"catalogue_operation":record["operation"]["name"],"method":rest.get("method"),"catalogue_path":rest.get("path")}
        report["rows"].append(row)
        hits=index.get((rest.get("method"),canonical(rest.get("path",""))),[])
        if len(hits)!=1:
            row["result"]="missing_or_ambiguous_official_endpoint"
            continue
        path,item,method=hits[0]
        operation=item[method]
        row.update(official_path=path,official_operation_id=operation.get("operationId"))
        # Preserve all request parameters, body, security and their constraints.
        # Remove only x-* vendor extensions at the operation level, normalize ID,
        # and reduce response schemas to status/description (F20 does not use them).
        # Unsupported request schema/auth is a measured rejection, never weakened.
        try:
            op={k:copy.deepcopy(v) for k,v in operation.items() if not k.startswith("x-") and k!="responses"}
            op["operationId"]=re.sub(r"[^a-zA-Z0-9_]", "_",op["operationId"])
            op["responses"]={k:{"description":"Official response schema not projected"} for k in operation["responses"]}
            op=resolve(op)
            shared=resolve(item.get("parameters",[]))
            path_item={method:op}
            if shared:path_item["parameters"]=shared
            projection={"openapi":spec["openapi"],"info":spec["info"],"servers":spec["servers"],"paths":{path:path_item}}
            if "security" in spec:projection["security"]=spec["security"]
            if "securitySchemes" in spec.get("components",{}):
                projection["components"]={"securitySchemes":spec["components"]["securitySchemes"]}
            p=work/f"{n}.json"
            p.write_text(json.dumps(projection,sort_keys=True))
            dest=work/f"{n}.manifest.json"
            gen=invoke("openapi","generate",p,"--provider",provider,"--out",dest)
            if gen.returncode:
                row.update(result="projection_rejected",generate_exit=gen.returncode)
                continue
            generated=json.loads(dest.read_bytes())["operations"]
            assert len(generated)==1
            actual=generated[0]
            assert actual["rest"]["method"]==method.upper() and actual["rest"]["path"]==path
            assert actual["operation"]["executionMode"]=="catalog_only"
            row["result"]="request_projection_generated"
            row["generated_operation"]=actual["operation"]["name"]
            row["generated_schema"]=actual["operation"]["inputSchema"]
            review=invoke("openapi","review",p,"--provider",provider)
            row["review_exit"]=review.returncode
        except (KeyError,ValueError,RecursionError) as exc:
            row.update(result="unsupported_projection",reason=type(exc).__name__)
report["counts"]={k:sum(r["result"]==k for r in report["rows"]) for k in sorted({r["result"] for r in report["rows"]})}
output.write_text(json.dumps(report,indent=2,sort_keys=True))
print(json.dumps({k:v for k,v in report.items() if k!="rows"},sort_keys=True))
assert len(report["rows"])==len(old["operations"]) and any("official_path" in r for r in report["rows"])
