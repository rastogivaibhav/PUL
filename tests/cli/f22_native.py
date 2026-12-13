import hashlib, os, platform, subprocess, sys, tempfile, time
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
sys.path.insert(0, str(ROOT / "scripts/release"))
import native

binary = Path(sys.argv[1]).resolve()
commit = subprocess.check_output(["git","rev-parse","HEAD"], text=True).strip()
target = native.target()
with tempfile.TemporaryDirectory() as tmp:
    work = Path(tmp)
    prefix = work / "install"
    state = work / "profile"
    state.mkdir()
    for name in ("config", "credential", "evidence"):
        (state/name).write_text(name)
    key, pub = work/"ci.key", work/"ci.pub"
    def release(*args):
        subprocess.run([binary, "release", *args], check=True)
    release("keygen", key, pub)
    pin = hashlib.sha256(pub.read_bytes()).hexdigest()
    for version in ("1.0.0","1.1.0","1.0.0"):
        archive = work/(version+".zip")
        proof = work/(version+".sig")
        if not archive.exists():
            release("bundle", version, commit, target, binary, ROOT, archive)
            release("sign", version, commit, target, archive, key, proof)
        args = [binary, pub, pin, version, commit, archive, proof, prefix]
        try:
            native.install(binary, pub, "0"*64, *args[3:])
        except ValueError:
            pass
        else:
            raise AssertionError("substituted pin accepted")
        start = time.monotonic()
        exe = native.install(*args)
        assert exe.read_bytes() == binary.read_bytes()
        assert (prefix/"release.json").is_file()
        if version == "1.1.0":
            if sys.platform == "darwin":
                native.brew_test(prefix, work)
            native.quickstart(args, work)
            assert time.monotonic()-start < 300
    native.uninstall(prefix)
    assert not prefix.exists()
    for name in ("config","credential","evidence"):
        assert (state/name).read_text() == name
    for name in ("config","credential","evidence"):
        (state/name).unlink()
    state.rmdir()
    assert not state.exists()
