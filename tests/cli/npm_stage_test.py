"""Offline tests for authenticated staging. No registry requests or secrets."""
import hashlib
import io
import json
from pathlib import Path
import subprocess
import sys
import tarfile
import tempfile
import unittest

sys.path.insert(0,str(Path(__file__).resolve().parents[2]/"scripts/release"))
import npm_stage as s

COMMIT="1"*40

def raw(value):
    return json.dumps(value).encode()

def make(root):
    rows=[]
    pins={}
    for target,name in s.NAMES.items():
        if target=="launcher":
            continue
        os_name,cpu=s.TARGETS[target].rsplit("-",1)
        exe="pul.exe" if os_name=="win32" else "pul"
        data={n:b"fixture" for n in ("README.md","THIRD_PARTY_NOTICES.md","LICENSE","sbom.cdx.json","f09_smoke.py","INSTALL.md","LINKED-LICENSES.txt","linked-licenses.json",exe)}
        data["release.json"]=raw(dict(version=s.VERSION,commit=COMMIT,target=target))
        data["provenance.json"]=raw({k:hashlib.sha256(data[n]).hexdigest() for k,n in (("sha256",exe),("sbomSHA256","sbom.cdx.json"),("noticesSHA256","LINKED-LICENSES.txt"),("licenceInventorySHA256","linked-licenses.json"))})
        pins[target]={"name":name,"files":{n:hashlib.sha256(b).hexdigest() for n,b in data.items()}}
        write(root,rows,target,data,dict(os=[os_name],cpu=[cpu]))
    write(root,rows,"launcher",{"cli.cjs":b"fixture","LICENSE":b"fixture","README.md":b"fixture",
        "pins.json":raw(dict(version=s.VERSION,commit=COMMIT,targets=pins))},
        dict(bin={"pul":"cli.cjs"},optionalDependencies={s.NAMES[t]:s.VERSION for t in s.TARGETS}))
    (root/"npm-fixture.json").write_bytes(raw(dict(private=False,version=s.VERSION,commit=COMMIT,packages=rows)))

def write(root,rows,target,data,extras):
    name=s.NAMES[target]
    meta=dict(name=name,version=s.VERSION,private=False,repository={"url":"https://github.com/rastogivaibhav/PUL.git"},**extras)
    data["package.json"]=raw(meta)
    file=name[1:].replace("/","-")+"-"+s.VERSION+".tgz"
    p=root/file
    with tarfile.open(p,"w:gz") as tar:
        for n,b in data.items():
            info=tarfile.TarInfo("package/"+n)
            info.size=len(b)
            tar.addfile(info,io.BytesIO(b))
    rows.append(dict(name=name,target=target,file=file,sha256=s.digest(p)))

class Staging(unittest.TestCase):
    def setUp(self):
        self.tmp=tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        self.root=Path(self.tmp.name)
        make(self.root)
        self.calls=[]
        self.owner=s.OWNER
        self.approved=True
    def fake(self,*args,anonymous=False):
        self.calls.append(args)
        if args[0]=="whoami":
            return self.owner
        if args[0]=="view" and args[2]=="dist.integrity":
            p=self.root/(args[1].split("@")[1].replace("/","-")+"-"+s.VERSION+".tgz")
            return json.dumps(s.integrity(p) if self.approved else "sha512-wrong")
        if args[0]=="view":
            raise subprocess.CalledProcessError(1,args,output='{"error":{"code":"E404"}}')
        if args[:2]==("stage","publish"):
            return "fixture stage"
        raise AssertionError(args)
    def writes(self):
        return [x for x in self.calls if x[:2]==("stage","publish")]
    def test_platforms(self):
        s.stage(self.root,COMMIT,"platforms",self.fake)
        self.assertEqual(len(self.writes()),5)
        self.assertTrue(all("preview" in c and "public" in c for c in self.writes()))
    def test_launcher_requires_approved_exact_platforms(self):
        self.approved=False
        with self.assertRaises(ValueError):
            s.stage(self.root,COMMIT,"launcher",self.fake)
        self.assertEqual(self.writes(),[])
        self.approved=True
        s.stage(self.root,COMMIT,"launcher",self.fake)
        self.assertEqual(len(self.writes()),1)
        self.assertIn("rastogivaibhav-cli-0.22.0-preview.1.tgz",self.writes()[0][2])
    def test_wrong_owner(self):
        self.owner="other"
        with self.assertRaises(ValueError):
            s.stage(self.root,COMMIT,"platforms",self.fake)
        self.assertEqual(self.writes(),[])
    def test_tamper_before_registry(self):
        p=next(self.root.glob("*.tgz"))
        with p.open("ab") as f:
            f.write(b"changed")
        with self.assertRaises(ValueError):
            s.stage(self.root,COMMIT,"platforms",self.fake)
        self.assertEqual(self.calls,[])
    def test_private_fixture_rejected(self):
        p=self.root/"npm-fixture.json"
        index=json.loads(p.read_bytes())
        index["private"]=True
        p.write_bytes(raw(index))
        with self.assertRaises(ValueError):
            s.stage(self.root,COMMIT,"platforms",self.fake)
        self.assertEqual(self.calls,[])
    def test_registry_error_fails_closed(self):
        def denied(*args,**kwargs):
            if args[0]=="whoami":
                return s.OWNER
            raise subprocess.CalledProcessError(1,args,output='{"error":{"code":"E401"}}')
        with self.assertRaises(ValueError):
            s.stage(self.root,COMMIT,"platforms",denied)

if __name__=="__main__":
    unittest.main()
