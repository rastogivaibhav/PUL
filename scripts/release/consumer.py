"""Build a disposable offline developer kit, then exercise it outside the checkout."""
import hashlib
import os
from pathlib import Path
import shutil
import subprocess
import sys
import tempfile
import time
import venv

ROOT = Path(__file__).resolve().parents[2]


def check(*cmd, **kwargs):
    subprocess.run(cmd, check=True, **kwargs)


def qualify(binary):
    commit = subprocess.check_output(["git","rev-parse","HEAD"],cwd=ROOT,text=True).strip()
    import native
    with tempfile.TemporaryDirectory() as temp:
        work = Path(temp)
        kit = work/"kit"
        kit.mkdir()
        sdk = work/"build"
        sdk.mkdir()
        for name in ("pul_client.py","pyproject.toml"):
            shutil.copyfile(ROOT/"sdk/python"/name,sdk/name)
        check(sys.executable,"-m","pip","wheel","--no-deps","-w",kit,sdk,cwd=work)
        wheel = next(kit.glob("*.whl"))
        hashes = {}
        for file in (wheel,ROOT/"tests/cli/f09_smoke.py",ROOT/"scripts/release/native.py",binary):
            if file != wheel:
                shutil.copyfile(file,kit/file.name)
            hashes[file.name] = hashlib.sha256(file.read_bytes()).hexdigest()
        key, pub = work/"fixture.key",kit/"release.pub"
        check(binary,"release","keygen",key,pub)
        pin = hashlib.sha256(pub.read_bytes()).hexdigest()
        for version in ("0.22.0-preview.1","0.22.0-preview.2"):
            archive = kit/(version+".zip")
            meta = [version,commit,native.target()]
            check(binary,"release","bundle",*meta,binary,ROOT,archive)
            check(binary,"release","sign",*meta,archive,key,kit/(version+".sig"))
        # Supply trusted hashes separately from the downloaded files.
        for name,digest in hashes.items():
            if hashlib.sha256((kit/name).read_bytes()).hexdigest()!=digest:
                raise ValueError("bootstrap integrity failure")
        (kit/binary.name).chmod(0o700)
        start = time.monotonic()
        venv.EnvBuilder(with_pip=True).create(work/"env")
        python = work/"env"/("Scripts/python.exe" if os.name=="nt" else "bin/python")
        env = {k:v for k,v in os.environ.items() if not k.startswith(("PYTHON","PUL_","GO","PIP_"))}
        env.update(PATH=str(python.parent),PIP_NO_INDEX="1",PIP_DISABLE_PIP_VERSION_CHECK="1")
        def consumer(*args):
            check(python,"-I","-B",*args,cwd=kit,env=env,timeout=120)
        consumer("-m","pip","install","--no-deps",wheel.name)
        consumer("-c","import pul_client,sys,shutil; assert pul_client.__file__.startswith(sys.prefix) and not shutil.which('go')")
        prefix = work/"installed"
        state = work/"user"
        state.mkdir()
        for name in ("config","credentials","receipts"):
            (state/name).write_text(name)
        for revision in (1,2,1):
            version = f"0.22.0-preview.{revision}"
            env.update(VERIFIER=str(kit/binary.name),PUBLIC=str(pub),PIN=pin,VERSION=version,
                       COMMIT=commit,ARCHIVE=str(kit/(version+".zip")),PROOF=str(kit/(version+".sig")),
                       PREFIX=str(prefix))
            consumer("native.py")
            if start:
                duration = time.monotonic()-start
                print(f"Offline consumer install and first receipt {duration:.2f}s")
                assert duration < 300
                start = None
        consumer("native.py","uninstall")
        consumer("-m","pip","uninstall","-y","pul-sdk")
        consumer("-c","import importlib.util; assert importlib.util.find_spec('pul_client') is None")
        assert not prefix.exists()
        assert all((state/name).read_text()==name for name in ("config","credentials","receipts"))


if __name__ == "__main__":
    qualify(Path(sys.argv[1]).resolve())
