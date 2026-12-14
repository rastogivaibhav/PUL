"""Collect linked Go module redistribution evidence; never approve licences automatically."""
import hashlib
import json
import os
from pathlib import Path
import re
import subprocess
import sys

ROOT=Path(__file__).resolve().parents[2]
TARGETS=("linux-amd64","linux-arm64","darwin-amd64","darwin-arm64","windows-amd64")
NOTICE=re.compile(r"(?i)^(licen[cs]e|notice|copying|copyright|patents)(?:$|[._-])")
def run(*args,env=None):
    return subprocess.check_output(args,cwd=ROOT,env=env,text=True)
def records(raw):
    d=json.JSONDecoder()
    i=0
    while i<len(raw):
        while i<len(raw) and raw[i].isspace():i+=1
        if i==len(raw):break
        item,i=d.raw_decode(raw,i)
        yield item
out=Path(sys.argv[1]).resolve()
out.mkdir(mode=0o700,parents=False,exist_ok=False)
env={k:v for k,v in os.environ.items() if not k.startswith(("GO","PUL_"))}
env.update(GOTOOLCHAIN="local",GOENV="off",GOWORK="off",GOFLAGS="",CGO_ENABLED="0")
run("go","mod","verify",env=env)
module_map={}
targets={}
source_files={}
comment_inputs=[]
goroot=Path(run("go","env","GOROOT",env=env).strip()).resolve()
REVIEW_MODULES={"github.com/modelcontextprotocol/go-sdk","modernc.org/libc","modernc.org/memory","modernc.org/sqlite"}
SOURCE_FIELDS=("GoFiles","CgoFiles","CFiles","CXXFiles","MFiles","HFiles","FFiles","SFiles","SwigFiles","SwigCXXFiles","SysoFiles","EmbedFiles")
MARKER=re.compile(rb"copyright|spdx-license-identifier|licen[cs]e|public domain|crlibm|go:embed",re.I)
def capture(pkg,base,component,target):
    folder=Path(pkg["Dir"]).resolve(strict=True)
    if not folder.is_relative_to(base):raise ValueError("package outside source root")
    for field in SOURCE_FIELDS:
        for filename in pkg.get(field,[]):
            file=(folder/filename).resolve(strict=True)
            if not file.is_relative_to(base) or not file.is_file():raise ValueError("selected source outside root")
            relative=file.relative_to(base).as_posix()
            key=(component,relative)
            if key not in source_files:
                h=hashlib.sha256();matches=[];count=0;size=0
                with file.open("rb") as stream:
                    for number,line in enumerate(stream,1):
                        size+=len(line);h.update(line)
                        if field not in {"EmbedFiles","SysoFiles"} and MARKER.search(line):
                            count+=1
                            if len(matches)<100:matches.append({"line":number,"text":line[:500].decode("utf-8",errors="replace").strip()})
                if file.suffix==".go" and component.startswith(("modernc.org/libc@","modernc.org/sqlite@")):
                    comment_inputs.append(dict(Path=str(file),Component=component,Relative=relative,
                        Header=component.startswith("modernc.org/libc@") and "/" in relative and
                        relative.split("/")[0] in {"limits","pthread","sys","uuid"}))
                source_files[key]={"component":component,"path":relative,"sha256":h.hexdigest(),"bytes":size,"targets":set(),"kinds":set(),"marker_count":count,"markers":matches,"markers_truncated":count>len(matches)}
            source_files[key]["targets"].add(target)
            source_files[key]["kinds"].add(field)
for target in TARGETS:
    osname,arch=target.split("-")
    binary=out/(target+".bin")
    actual=dict(env,GOOS=osname,GOARCH=arch)
    run("go","build","-trimpath","-mod=readonly","-o",str(binary),"./cmd/pul",env=actual)
    info=run("go","version","-m",str(binary),env=env)
    binary.unlink()
    linked={}
    for line in info.splitlines():
        fields=line.split()
        if fields and fields[0]=="=>":raise ValueError("module replacement")
        if fields and fields[0]=="dep":linked[fields[1]]=fields[2]
    if not linked:raise ValueError("empty linked dependencies")
    targets[target]=linked
    for pkg in records(run("go","list","-deps","-mod=readonly","-json","./cmd/pul",env=actual)):
        m=pkg.get("Module")
        if not m:
            if pkg.get("Dir") and Path(pkg["Dir"]).resolve().is_relative_to(goroot):
                capture(pkg,goroot,"Go",target)
            continue
        if m.get("Main") or m.get("Path") not in linked:continue
        if m.get("Replace") or m.get("Version")!=linked[m["Path"]]:
            raise ValueError("module identity mismatch")
        key=(m["Path"],m["Version"])
        base=Path(m["Dir"]).resolve()
        package=Path(pkg["Dir"]).resolve()
        if not package.is_relative_to(base):raise ValueError("package outside module")
        row=module_map.setdefault(key,{"root":base,"packages":set(),"targets":set()})
        if row["root"]!=base:raise ValueError("inconsistent module path")
        row["packages"].add(package.relative_to(base).as_posix())
        row["targets"].add(target)
        if m["Path"] in REVIEW_MODULES:
            capture(pkg,base,m["Path"]+"@"+m["Version"],target)
    if not all((module,version) in module_map for module,version in linked.items()):
        raise ValueError("linked dependency missing package evidence")
goroot=Path(run("go","env","GOROOT",env=env).strip())
goversion=run("go","env","GOVERSION",env=env).strip()
report={"commit":run("git","rev-parse","HEAD").strip(),"go":goversion,"targets":targets,"review":"pending","modules":[]}
total=0
def collect(base,dest):
    global total
    notices=[]
    for path in sorted(base.rglob("*")):
        if not NOTICE.match(path.name) or not path.is_file() or path.is_symlink():continue
        if not path.resolve().is_relative_to(base.resolve()):raise ValueError("notice escapes source")
        if path.stat().st_size>2<<20:raise ValueError("notice too large")
        raw=path.read_bytes()
        total+=len(raw)
        if total>32<<20:raise ValueError("notice corpus too large")
        rel=path.relative_to(base)
        target=dest/rel
        target.parent.mkdir(parents=True,exist_ok=True)
        target.write_bytes(raw)
        notices.append({"path":rel.as_posix(),"sha256":hashlib.sha256(raw).hexdigest(),"bytes":len(raw)})
    return notices
for n,((module,version),row) in enumerate(sorted(module_map.items())):
    dest=out/"notices"/str(n)
    report["modules"].append({"module":module,"version":version,"targets":sorted(row["targets"]),
        "linked_packages":sorted(row["packages"]),"notice_directory":str(n),
        "notices":collect(row["root"],dest),"decision":"pending_review"})
report["toolchain_notices"]=collect(goroot,out/"notices"/"go")
selected=[dict(row,targets=sorted(row["targets"]),kinds=sorted(row["kinds"])) for _,row in sorted(source_files.items())]
assert all(any(r["component"].startswith(name+"@") for r in selected) for name in REVIEW_MODULES)
assert any(r["component"]=="Go" for r in selected)
(out/"selected-source-evidence.json").write_text(json.dumps({"commit":report["commit"],"go":goversion,"scope":"Go list target-selected compilation inputs; not proof of individual symbol linkage or legal approval","files":selected},sort_keys=True,indent=2))
print(json.dumps({"selected_files":len(selected),"embedded_or_object_files":sum(bool(set(r["kinds"]) & {"EmbedFiles","SysoFiles"}) for r in selected),"truncated_marker_lists":sum(r["markers_truncated"] for r in selected)},sort_keys=True))
with (out/"complete-source-comment-evidence.jsonl").open("xb") as evidence:
    subprocess.run(["go","run",str(ROOT/"scripts/release/source-licence-evidence.go")],
        cwd=ROOT,env=env,input=json.dumps(comment_inputs).encode(),stdout=evidence,check=True)
(out/"linked-licences.json").write_text(json.dumps(report,sort_keys=True,indent=2))
print(json.dumps({"linked_modules":len(report["modules"]),"targets":len(targets),
    "modules_without_notices":[r["module"] for r in report["modules"] if not r["notices"]],
    "notice_bytes":total,"decision":"pending_review"},sort_keys=True))
