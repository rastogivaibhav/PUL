"""Acceptance against the actual PUL executable, not a mocked generator."""
import hashlib
import importlib.util
import json
from pathlib import Path
import sys
import tempfile

root=Path(__file__).resolve().parents[2]
spec=importlib.util.spec_from_file_location("compiler",root/"scripts/integration/compile.py")
compiler=importlib.util.module_from_spec(spec)
spec.loader.exec_module(compiler)
binary=Path(sys.argv[1]).resolve()
def operation(id):
    return {"operationId":id,"responses":{"200":{"description":"OK"}}}
doc={"openapi":"3.0.3","info":{"title":"Fixture","version":"1"},"servers":[{"url":"https://example.com"}],
     "components":{"schemas":{"Unused":{"type":"string","description":"a"*(5<<20)}},"responses":{"Recursive":{"description":"fixture","content":{"application/json":{"schema":{"$ref":"#/components/schemas/Unused"}}}}}},
     "paths":{"/safe":{"get":operation("read_safe")},
              "/second":{"get":dict(operation("read_second"),responses={"200":{"$ref":"#/components/responses/Recursive"}})},
              "/duplicate1":{"get":operation("a-b")},
              "/duplicate2":{"get":operation("a_b")},
              "/external":{"get":dict(operation("external"),parameters=[{"$ref":"https://example.com/evil"}])},
              "/override":{"get":dict(operation("override"),servers=[{"url":"https://other.example.com"}])}}}
with tempfile.TemporaryDirectory() as tmp:
    d=Path(tmp)
    source=d/"large.json"
    raw=json.dumps(doc).encode()
    assert len(raw)>4<<20
    source.write_bytes(raw)
    digest=hashlib.sha256(raw).hexdigest()
    first=compiler.compile_source(source,digest,"fixture",binary,d/"first")
    second=compiler.compile_source(source,digest,"fixture",binary,d/"second")
    assert first==second and first["authority"]=="none"
    assert first["operationCount"]==6 and first["generated"]==2,first
    assert {r["path"] for r in first["rows"] if r["status"]=="generated"}=={"/safe","/second"}
    assert len(list((d/"first").glob("*.manifest.json")))==2
    row=next(r for r in first["rows"] if r["path"]=="/second")
    assert "responses:request-only" in row["omittedMetadata"]
    projection=json.loads((d/"first"/(row["projectionSHA256"]+".source.json")).read_bytes())
    assert projection["paths"]["/second"]["get"]["responses"]=={"200":{"description":"Response contract not compiled"}}
    assert "components" not in projection
    for file in (d/"first").iterdir():
        assert file.read_bytes()==(d/"second"/file.name).read_bytes()
    for pin,out in [("0"*64,d/"bad"),(digest,d/"first")]:
        try:compiler.compile_source(source,pin,"fixture",binary,out)
        except ValueError:pass
        else:raise AssertionError("invalid digest or overwrite accepted")
    duplicate=b'{"openapi":"3.0.3","openapi":"3.0.3","paths":{},"info":{}}'
    source.write_bytes(duplicate)
    try:compiler.compile_source(source,hashlib.sha256(duplicate).hexdigest(),"fixture",binary,d/"duplicate")
    except ValueError:pass
    else:raise AssertionError("duplicate key accepted")
print("F23 offline compiler acceptance: large source, deterministic output, collision, reference, server override and digest rejection PASS")
