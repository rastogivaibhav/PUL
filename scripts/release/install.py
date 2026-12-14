"""Install a ZIP authenticated by an independently verified SHA-256 pin."""
import hashlib
import io
import json
import os
from pathlib import Path
import platform
import re
import shutil
import subprocess
import sys
import tempfile
import zipfile


def require(ok, reason):
    if not ok:
        raise ValueError(reason)


def digest(data):
    return hashlib.sha256(data).hexdigest()


def inventory(folder):
    result = {}
    for path in folder.rglob("*"):
        require(not path.is_symlink() and not getattr(path, "is_junction", lambda: False)(),
                "linked installation path")
        name = path.relative_to(folder).as_posix()
        if name != ".pul-files":
            result[name] = None if path.is_dir() else digest(path.read_bytes())
    return result


def check_prefix(folder):
    require(not folder.is_symlink() and not getattr(folder, "is_junction", lambda: False)(),
            "linked prefix")
    if folder.exists():
        marker = folder/".pul-files"
        require(marker.is_file() and not marker.is_symlink(), "unmanaged prefix")
        require(inventory(folder) == json.loads(marker.read_text()), "preserve modified files first")


def install(folder, archive, pin, version, commit):
    machine = platform.machine().lower()
    arch = {"arm64":"arm64", "aarch64":"arm64", "amd64":"amd64", "x86_64":"amd64"}.get(machine)
    target = platform.system().lower() + "-" + str(arch)
    require(target in {"linux-amd64", "linux-arm64", "darwin-amd64", "darwin-arm64",
                       "windows-amd64"}, "unsupported platform")
    with open(archive, "rb") as stream:
        data = stream.read((128 << 20) + 1)
    require(len(data) <= 128 << 20 and digest(data) == pin, "archive checksum mismatch")
    exe = "pul.exe" if target.startswith("windows") else "pul"
    identity = dict(version=version, commit=commit, target=target)
    with tempfile.TemporaryDirectory(dir=folder.parent) as temp:
        stage = Path(temp)/"new"
        stage.mkdir()
        with zipfile.ZipFile(io.BytesIO(data)) as z:
            require(len(z.infolist()) <= 512, "too many members")
            for item in z.infolist():
                name = item.filename
                require(item.compress_type == zipfile.ZIP_STORED and
                        (name in {exe, "release.json", "README.md", "THIRD_PARTY_NOTICES.md",
                                  "third_party/aci/LICENSE", "LICENSE", "sbom.cdx.json",
                                  "provenance.json", "f09_smoke.py", "INSTALL.md",
                                  "LINKED-LICENSES.txt", "linked-licenses.json"} or
                         re.fullmatch(r"pul-integrations/[a-z0-9_]{1,80}/pul\.manifest\.json", name)),
                        "unexpected member")
                dest = stage/name
                dest.parent.mkdir(parents=True, exist_ok=True)
                with dest.open("xb") as out:
                    out.write(z.read(item))
        require(json.loads((stage/"release.json").read_bytes()) == identity, "wrong release")
        proof = json.loads((stage/"provenance.json").read_bytes())
        require(all(proof[k] == v for k, v in identity.items()) and
                proof["sha256"] == digest((stage/exe).read_bytes()) and
                proof["sbomSHA256"] == digest((stage/"sbom.cdx.json").read_bytes()), "invalid proof")
        notices = (stage/"LINKED-LICENSES.txt").read_bytes()
        notice_inventory = (stage/"linked-licenses.json").read_bytes()
        require(proof["noticesSHA256"] == digest(notices) and
                proof["licenceInventorySHA256"] == digest(notice_inventory), "invalid licence evidence")
        (stage/exe).chmod(0o755)
        actual = subprocess.check_output([stage/exe, "version"], timeout=10)
        require(json.loads(actual) == dict(identity, clean=True, preview=True,
                                           timestamp=proof["timestamp"]), "wrong executable")
        print(actual.decode().strip(), flush=True)
        subprocess.run([sys.executable, "-I", "-B", stage/"f09_smoke.py", stage/exe],
                       check=True, timeout=150)
        (stage/".pul-files").write_text(json.dumps(inventory(stage)))
        check_prefix(folder)
        old = folder.with_name(folder.name + ".previous")
        require(not old.exists() and not old.is_symlink(), "recover previous install first")
        replacing = folder.exists()
        if replacing:
            folder.rename(old)
        try:
            stage.rename(folder)
        except OSError:
            if replacing:
                old.rename(folder)
            raise
        if replacing:
            shutil.rmtree(old)


if __name__ == "__main__":
    args = sys.argv[1:]
    require(len(args) == 5 or (len(args) == 2 and args[0] == "uninstall"),
            "expected ZIP SHA256 VERSION COMMIT PREFIX or uninstall PREFIX")
    prefix = Path(args[-1])
    reserved = False
    if os.name == "nt":
        check = getattr(os.path, "isreserved", None)
        reserved = check(prefix.name) if check else prefix.is_reserved()
    require(prefix.name not in {"", ".", ".."} and not reserved, "invalid prefix")
    prefix = prefix.parent.resolve(strict=True)/prefix.name
    check_prefix(prefix)
    if len(args) == 2:
        if prefix.exists():
            with tempfile.TemporaryDirectory(dir=prefix.parent) as temp:
                prefix.rename(Path(temp)/"old")
    else:
        install(prefix, *args[:-1])
