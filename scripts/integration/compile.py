#!/usr/bin/env python3
"""Offline large-specification compiler. Produces catalogue candidates, never authority."""
import argparse
from collections import Counter
import hashlib
import json
import os
from pathlib import Path
import re
import subprocess
import tempfile

MAX_SOURCE = 32 << 20
MAX_PROJECTION = 4 << 20
MAX_OPERATIONS = 4096
METHODS = ("get","head","options","post","put","patch","delete")
GROUPS = {"schemas","parameters","requestBodies","responses","securitySchemes"}

def unique(pairs):
    result = {}
    for k,v in pairs:
        if k in result:
            raise ValueError("duplicate JSON key")
        result[k] = v
    return result

def bad_number(value):
    raise ValueError("non-JSON number")

def encode(obj):
    return json.dumps(obj, sort_keys=True, separators=(",",":"), ensure_ascii=True, allow_nan=False).encode()

def load(path, expected):
    with path.open("rb") as f:
        raw = f.read(MAX_SOURCE+1)
    if len(raw)>MAX_SOURCE or hashlib.sha256(raw).hexdigest()!=expected:
        raise ValueError("source size or digest mismatch")
    doc=json.loads(raw,object_pairs_hook=unique,parse_constant=bad_number)
    if not isinstance(doc,dict) or not re.fullmatch(r"3\.[01]\.[0-9]+",doc.get("openapi","")):
        raise ValueError("unsupported OpenAPI version")
    if not isinstance(doc.get("paths"),dict) or not isinstance(doc.get("info"),dict):
        raise ValueError("missing paths or info")
    return doc

def operations(doc):
    count=0
    for path,item in sorted(doc["paths"].items()):
        if not isinstance(item,dict):
            raise ValueError("invalid path item")
        for method in METHODS:
            if method in item:
                count+=1
                if count>MAX_OPERATIONS:
                    raise ValueError("operation count exceeds budget")
                yield path,item,method

def project(doc,path,item,method):
    # Never silently erase unknown request fields, server overrides, security or
    # schema constraints. F20 makes the final bounded validation decision.
    if any(k not in {"openapi","info","servers","paths","components","security","tags","externalDocs","jsonSchemaDialect"} and not k.startswith("x-") for k in doc):
        raise ValueError("unsupported root semantics")
    if "jsonSchemaDialect" in doc:
        raise ValueError("custom schema dialect")
    if any(k not in METHODS+("parameters","summary","description") for k in item):
        raise ValueError("unsupported path-level semantics")
    op=item[method]
    if not isinstance(op,dict):
        raise ValueError("invalid operation")
    op=dict(op)
    # GitHub publishes x-github metadata; retain the source hash and report its
    # omission. No other extension is implicitly trusted or stripped.
    omitted=[]
    if "x-github" in op:
        del op["x-github"]
        omitted.append("x-github")
    opid=op.get("operationId","")
    if not isinstance(opid,str) or not opid:
        raise ValueError("missing operation ID")
    norm=re.sub(r"[^A-Za-z0-9_]","_",opid)
    op["operationId"]=norm
    # F20 only checks that responses is an object. A request-only projection
    # must not traverse recursive response graphs or claim response validation.
    responses=op.get("responses")
    if not isinstance(responses,dict) or not responses:
        raise ValueError("missing response definitions")
    op["responses"]={code:{"description":"Response contract not compiled"} for code in responses}
    omitted.append("responses:request-only")
    # Preserve source identity and explicitly distinguish the projection from
    # the original. F20 binds the projection bytes to the review digest.
    out={"openapi":doc["openapi"],"info":doc["info"],"paths":{path:{method:op}}}
    for key in ("servers","security"):
        if key in doc:out[key]=doc[key]
    for key in ("parameters","summary","description"):
        if key in item:out["paths"][path][key]=item[key]
    components=doc.get("components",{})
    selected={}
    if "securitySchemes" in components:
        selected["securitySchemes"]=components["securitySchemes"]
    budget=[0]
    visited=set()
    def collect(v,depth=0):
        budget[0]+=1
        if budget[0]>100000 or depth>24:
            raise ValueError("reference traversal budget exceeded")
        if isinstance(v,list):
            for x in v:collect(x,depth+1)
        elif isinstance(v,dict):
            if "$dynamicRef" in v or "$recursiveRef" in v:
                raise ValueError("dynamic reference")
            if "$ref" in v:
                ref=v["$ref"]
                if len(v)!=1 or not isinstance(ref,str):
                    raise ValueError("unsupported reference")
                m=re.fullmatch(r"#/components/([A-Za-z]+)/([A-Za-z0-9_.-]{1,128})",ref)
                if not m or m[1] not in GROUPS:
                    raise ValueError("external or unsupported reference")
                if ref not in visited:
                    visited.add(ref)
                    try:target=components[m[1]][m[2]]
                    except (KeyError,TypeError):raise ValueError("missing component") from None
                    selected.setdefault(m[1],{})[m[2]]=target
                    collect(target,depth+1)
            else:
                for x in v.values():collect(x,depth+1)
    collect(out)
    # Each referenced component was visited once. Rewalking the entire graph
    # double-counts its budget; visit security metadata separately.
    if "securitySchemes" in selected:
        collect(selected["securitySchemes"])
    if selected:
        out["components"]=selected
    raw=encode(out)
    if len(raw)>MAX_PROJECTION:
        raise ValueError("projection exceeds F20 budget")
    return raw,opid,norm,omitted

def compile_source(source,digest,provider,binary,out):
    if not re.fullmatch(r"[a-z][a-z0-9_]{0,39}",provider):
        raise ValueError("invalid provider")
    if out.exists() or out.is_symlink():
        raise ValueError("output already exists")
    doc=load(source,digest)
    items=list(operations(doc))
    rows=[]
    names=Counter()
    for _,item,method in items:
        op=item[method]
        if isinstance(op,dict) and isinstance(op.get('operationId'),str):
            names[re.sub(r'[^A-Za-z0-9_]','_',op['operationId']).lower()]+=1
    with tempfile.TemporaryDirectory(dir=out.parent) as tmp:
        stage=Path(tmp)/"result"
        stage.mkdir()
        for path,item,method in items:
            row={"method":method.upper(),"path":path}
            rows.append(row)
            try:
                projection,old_id,norm,omitted=project(doc,path,item,method)
                row.update(operationId=old_id,normalizedId=norm,omittedMetadata=omitted)
                name=norm.lower()
                if names[name]!=1:
                    raise ValueError("normalized operation ID collision")
                pin=hashlib.sha256(projection).hexdigest()
                row["projectionSHA256"]=pin
                with tempfile.TemporaryDirectory() as work:
                    p=Path(work)/"operation.json"
                    p.write_bytes(projection)
                    dest=Path(work)/"manifest.json"
                    # No provider credential environment, no runtime startup.
                    env={k:v for k,v in os.environ.items() if k in {"PATH","SYSTEMROOT","WINDIR","TMP","TEMP","TMPDIR"}}
                    result=subprocess.run([str(binary.resolve()),"openapi","generate",str(p),"--provider",provider,"--out",str(dest)],cwd=work,env=env,capture_output=True,timeout=30)
                    if result.returncode:
                        row.update(status="rejected",reason="F20 validation rejected projection")
                        continue
                    manifest=json.loads(dest.read_bytes())
                    ops=manifest["operations"]
                    if len(ops)!=1 or ops[0]["operation"]["executionMode"]!="catalog_only":
                        raise RuntimeError("compiler attempted executable promotion")
                    if ops[0]["rest"]["method"]!=method.upper() or ops[0]["rest"]["path"]!=path:
                        raise RuntimeError("generated contract changed endpoint")
                    (stage/(pin+".manifest.json")).write_bytes(encode(manifest))
                    (stage/(pin+".source.json")).write_bytes(projection)
                    row.update(status="generated",manifestSHA256=hashlib.sha256(encode(manifest)).hexdigest())
            except (ValueError,RecursionError) as exc:
                row.update(status="rejected",reason=str(exc))
        report={"sourceSHA256":digest,"provider":provider,"operationCount":len(items),"generated":sum(r["status"]=="generated" for r in rows),"authority":"none","rows":rows}
        (stage/"report.json").write_bytes(encode(report))
        if out.exists() or out.is_symlink():raise ValueError("output already exists")
        stage.rename(out)
    return report

if __name__=="__main__":
    p=argparse.ArgumentParser(description=__doc__)
    p.add_argument("--source",required=True,type=Path)
    p.add_argument("--sha256",required=True)
    p.add_argument("--provider",required=True)
    p.add_argument("--pul",required=True,type=Path)
    p.add_argument("--out",required=True,type=Path)
    args=p.parse_args()
    report=compile_source(args.source,args.sha256,args.provider,args.pul,args.out)
    print(json.dumps({k:v for k,v in report.items() if k!="rows"},sort_keys=True))
