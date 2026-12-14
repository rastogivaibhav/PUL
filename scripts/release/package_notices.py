"""Deterministic notice corpus from the actual linked module set.

This collects evidence and verbatim notices, not legal approval. Strict
publication licensing remains independent and must review embedded source
headers, nested third-party material and any source-offer obligations.
"""
import hashlib
import json
import os
from pathlib import Path
import re
import subprocess
from source_notices import go_notices

NOTICE=re.compile(r"(?i)^(licen[cs]e|notice|copying|copyright|patents)(?:$|[._-])")
MAX_CORPUS=32<<20
MAX_NOTICE=2<<20
APACHE_PATH="third_party/apache/LICENSE-2.0.txt"
APACHE_BLOB="137069b823873b8bcf42979bcf8e9371052d26a2"

def apache_terms(source):
    raw=(source/APACHE_PATH).read_bytes()
    blob=hashlib.sha1(b"blob "+str(len(raw)).encode()+b"\0"+raw).hexdigest()
    if blob!=APACHE_BLOB:
        raise ValueError("Apache-2.0 supplement differs from reviewed SPDX source")
    return raw

def sha(raw):
    return hashlib.sha256(raw).hexdigest()

def go(*args,root,env):
    return subprocess.check_output(["go",*args],cwd=root,env=env,text=True).strip()

def collect(stage,source,components):
    env={k:v for k,v in os.environ.items() if not k.startswith(("GO","PUL_"))}
    env.update(GOTOOLCHAIN="local",GOENV="off",GOWORK="off",GOFLAGS="",CGO_ENABLED="0")
    body=bytearray(b"PUL linked dependency notices\nVerbatim source notice bytes follow. Licence review status is recorded separately.\n")
    inventory=[]
    def append_component(name,version,base):
        base=base.resolve(strict=True)
        files=[]
        candidates=[]
        for p in sorted(base.rglob("*")):
            if not NOTICE.match(p.name) or p.is_symlink() or not p.is_file():
                continue
            if not p.resolve().is_relative_to(base):
                raise ValueError("notice escapes source tree")
            if p.stat().st_size>MAX_NOTICE:
                raise ValueError("notice exceeds member limit")
            candidates.append((p.relative_to(base).as_posix(),p.read_bytes()))
        if name=="go.yaml.in/yaml/v3":
            supplement="PUL-supplemental/Apache-2.0.txt"
            if any(rel==supplement for rel,_ in candidates):
                raise ValueError("supplement path collision")
            candidates.append((supplement,apache_terms(source)))
        if name=="Go":
            candidates.extend(go_notices(source,base,version))
        if len({rel for rel,_ in candidates})!=len(candidates):
            raise ValueError("duplicate notice path")
        for rel,raw in candidates:
            if any(ord(ch)<32 for ch in rel):
                raise ValueError("invalid notice path")
            header=("\n--- "+name+"@"+version+" / "+rel+" ---\n").encode("utf-8")
            if len(body)+len(header)+len(raw)+1>MAX_CORPUS:
                raise ValueError("notice corpus exceeds package limit")
            body.extend(header)
            offset=len(body)
            body.extend(raw)
            body.extend(b"\n")
            files.append(dict(path=rel,sha256=sha(raw),offset=offset,bytes=len(raw)))
        if not files:
            raise ValueError("no notice evidence for "+name)
        inventory.append(dict(name=name,version=version,files=files))
    for component in sorted(components,key=lambda x:(x["name"],x["version"])):
        name,version=component["name"],component["version"]
        if name=="Go":
            if go("env","GOVERSION",root=source,env=env)!=version:
                raise ValueError("toolchain mismatch")
            base=Path(go("env","GOROOT",root=source,env=env))
        else:
            m=json.loads(go("list","-mod=readonly","-m","-json",name,root=source,env=env))
            if m.get("Path")!=name or m.get("Version")!=version or "Replace" in m:
                raise ValueError("linked module identity mismatch")
            base=Path(m["Dir"])
        append_component(name,version,base)
    manifest=json.dumps(dict(schema=1,components=inventory,corpusSHA256=sha(body)),
                        sort_keys=True,separators=(",",":")).encode()
    (stage/"LINKED-LICENSES.txt").write_bytes(body)
    (stage/"linked-licenses.json").write_bytes(manifest)
    return sha(body),sha(manifest)
