"""D02/D04/D06/D07. Exercise the actual native release ZIP without a checkout."""
import hashlib
import os
from pathlib import Path
import shutil
import subprocess
import sys
import tempfile
import time

archive, version, commit = sys.argv[1:]
root = Path(__file__).resolve().parents[2]
with tempfile.TemporaryDirectory() as tmp:
    work = Path(tmp)
    shutil.copyfile(root/"scripts/release/install.py", work/"install.py")
    package = work/Path(archive).name
    shutil.copyfile(archive, package)
    pin = hashlib.sha256(package.read_bytes()).hexdigest()
    prefix = work/"preview"
    env = dict(PATH=str(work), HOME=str(work), LANG="C.UTF-8")
    # Windows requires these OS bootstrap values even with a toolchain-free PATH.
    if os.name == "nt":
        for key in ("SYSTEMROOT", "WINDIR", "TEMP", "TMP", "USERPROFILE"):
            if key in os.environ:
                env[key] = os.environ[key]

    def invoke(*args, reject=False):
        result = subprocess.run([sys.executable, "-I", "-B", "install.py", *args],
                                env=env, cwd=work, timeout=180)
        if (result.returncode != 0) != reject:
            raise RuntimeError("unexpected installer result")

    args = [package.name, pin, version, commit, prefix.name]
    invoke(package.name, "0"*64, *args[2:], reject=True)
    invoke(*args[:3], "0"*40, prefix.name, reject=True)
    invoke(package.name, pin, "9.9.9", commit, prefix.name, reject=True)
    assert not prefix.exists()
    prefix.mkdir()
    (prefix/"pul").write_text("unmanaged")
    invoke(*args, reject=True)
    assert (prefix/"pul").read_text() == "unmanaged"
    prefix.rename(work/"existing")
    start = time.monotonic()
    invoke(*args)
    print("D06 isolated install through smoke seconds", time.monotonic()-start, flush=True)
    invoke(*args)
    (prefix/"config").write_text("preserve")
    invoke(*args, reject=True)
    invoke("uninstall", prefix.name, reject=True)
    assert (prefix/"config").read_text() == "preserve"
    (prefix/"config").unlink()
    with package.open("ab") as out:
        out.write(b"tampered")
    invoke(*args, reject=True)
    invoke("uninstall", prefix.name)
    assert not prefix.exists() and (work/"existing/pul").read_text() == "unmanaged"
