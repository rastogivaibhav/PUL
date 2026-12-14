"""Compare measured compiler outputs against historical metadata, never executable claims."""
import collections
import json
from pathlib import Path
import re
import sys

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
    old=json.loads((root/"pul-integrations"/provider/"pul.manifest.json").read_bytes())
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
Path(sys.argv[-1]).write_text(json.dumps(results,sort_keys=True,indent=2))
