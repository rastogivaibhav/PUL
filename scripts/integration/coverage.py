"""Compare measured compiler outputs against historical metadata, never executable claims."""
import collections
import json
from pathlib import Path
import re
import sys
import subprocess

root=Path(__file__).resolve().parents[2]
results={}
for name in sys.argv[1:-1]:
    report=json.loads(Path(name).read_bytes())
    provider=report["provider"]
    assert report["authority"]=="none"
    assert report["operationCount"]==len(report["rows"])
    assert all(r["status"] in {"generated","rejected"} for r in report["rows"])
    assert report["generated"]==sum(r["status"]=="generated" for r in report["rows"])
    assert len({(r["method"],r["path"]) for r in report["rows"]})==len(report["rows"])
    def key(method,path):
        return method.upper(),re.sub(r"\{[^}]+\}","{}",path)
    groups=collections.defaultdict(list)
    for row in report["rows"]:
        groups[key(row["method"],row["path"])].append(row)
    assert provider in {"github","stripe"}
    # Historical metadata is evidence only; never restore or package the catalogue.
    old=json.loads(subprocess.check_output(["git","show","f36ba8a0bd4ab956526739ecd3b9db70a2e5cd2b:pul-integrations/"+provider+"/pul.manifest.json"],cwd=root))
    historical=[]
    for entry in old["operations"]:
        rest=entry.get("rest") or {}
        rows=groups.get(key(rest.get("method",""),rest.get("path","")),[])
        status="unmatched_or_ambiguous" if len(rows)!=1 else rows[0]["status"]
        historical.append({"operation":entry["operation"]["name"],"status":status})
    result={"official_operations":report["operationCount"],"generated":report["generated"],
            "rejection_reasons":dict(collections.Counter(r["reason"] for r in report["rows"] if r["status"]=="rejected")),
            "historical_operations":len(historical),
            "historical_counts":dict(collections.Counter(r["status"] for r in historical)),
            "historical_rows":historical,"source_sha256":report["sourceSHA256"]}
    results[provider]=result
    print(provider,json.dumps({k:v for k,v in result.items() if k!="historical_rows"},sort_keys=True))
assert set(results)=={"github","stripe"}
assert sum(r["official_operations"] for r in results.values())==1907
assert sum(r["generated"] for r in results.values())>=1000
Path(sys.argv[-1]).write_text(json.dumps(results,sort_keys=True,indent=2))
