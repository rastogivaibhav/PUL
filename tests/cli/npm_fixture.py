"""Install exact private tarballs offline and verify real CLI, notices and tamper denial."""
import hashlib
import json
import os
from pathlib import Path
import platform
import shutil
import subprocess
import sys
import tempfile

root=Path(sys.argv[1]).resolve()
index=json.loads((root/"npm-fixture.json").read_text())
target=sys.argv[2]
public=len(sys.argv)==4 and sys.argv[3]=="--public-preview"
assert (index["private"] is False and index["version"]=="0.22.0-preview.1") if public else (index["private"] is True and index["version"]=="0.0.0-f22-ci")
entries={p["target"]:p for p in index["packages"]}
assert len(entries)==6
for p in entries.values():
    assert hashlib.sha256((root/p["file"]).read_bytes()).hexdigest()==p["sha256"]
with tempfile.TemporaryDirectory(prefix="pul-npm-") as work:
    work=Path(work)
    env={k:v for k,v in os.environ.items() if not k.startswith(("PUL_","NPM_CONFIG_","npm_config_"))}
    env.update(npm_config_cache=str(work/"cache"),npm_config_offline="true",
               npm_config_ignore_scripts="true",npm_config_audit="false",npm_config_fund="false",
               npm_config_registry="https://invalid.invalid/")
    npm=shutil.which("npm")
    assert npm
    def run(*args,check=True):
        return subprocess.run([str(x) for x in args],cwd=work,env=env,check=check,
                              capture_output=True,text=True,timeout=180)
    (work/"package.json").write_text('{"name":"pul-consumer-fixture","version":"0.0.0","private":true}')
    args=[npm,"install","--offline","--ignore-scripts","--no-audit","--no-fund","--no-package-lock",
          root/entries[target]["file"],root/entries["launcher"]["file"]]
    result=run(*args,check=False)
    if result.returncode:
        raise RuntimeError(result.stderr[-5000:])
    package=work/"node_modules"/entries[target]["name"]
    cli=work/"node_modules"/entries["launcher"]["name"]
    pins=json.loads((cli/"pins.json").read_text())
    assert pins["commit"]==index["commit"] and pins["version"]==index["version"]
    expected=pins["targets"][target]["files"]
    for name,digest in expected.items():
        assert hashlib.sha256((package/name).read_bytes()).hexdigest()==digest
    assert {p.name for p in package.iterdir()}==set(expected)|{"package.json"}
    for folder in (cli,package):
        meta=json.loads((folder/"package.json").read_text())
        assert meta["private"] is (not public) and not meta.get("scripts")
    # Use npm's generated command shim, including Windows .cmd.
    r=run(npm,"exec","--offline","--","pul","version")
    actual=json.loads(r.stdout)
    assert actual["commit"]==index["commit"] and actual["version"]==index["version"] and actual["target"]==target
    exe=package/("pul.exe" if platform.system()=="Windows" else "pul")
    # Run the identical shipped native smoke test after npm installs the exact executable.
    s=run(sys.executable,"-I","-B",package/"f09_smoke.py",exe)
    assert "F09 native binary smoke PASS" in s.stdout
    # Tampered notice or executable must not launch, even for version.
    for filename in ("LINKED-LICENSES.txt",exe.name):
        path=package/filename
        original=path.read_bytes()
        try:
            path.write_bytes(original+b"tamper")
            denied=run("node",cli/"cli.cjs","version",check=False)
            assert denied.returncode!=0 and "invalid platform package" in denied.stderr
        finally:
            path.write_bytes(original)
    # Missing optional package must fail closed, never download a binary.
    hidden=package.with_name(package.name+"-hidden")
    package.rename(hidden)
    denied=run("node",cli/"cli.cjs","version",check=False)
    assert denied.returncode!=0 and "invalid platform package" in denied.stderr
    hidden.rename(package)
    result=run(npm,"uninstall","--offline","--ignore-scripts","--no-audit","--no-fund",
               entries["launcher"]["name"],entries[target]["name"],check=False)
    assert result.returncode==0, result.stderr
    assert not cli.exists() and not package.exists()
print("PUL npm offline native qualification PASS",target)
