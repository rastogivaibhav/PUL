"""Per-user PUL installation into a dedicated private directory."""
import hashlib
import os
from pathlib import Path
import platform
import shutil
import subprocess
import sys
import tempfile
import zipfile

ROOT = Path(__file__).resolve().parents[2]


def target():
    arch = {"x86_64":"amd64","amd64":"amd64","arm64":"arm64","aarch64":"arm64"}
    return platform.system().lower()+"-"+arch[platform.machine().lower()]


def managed(prefix):
    marker = prefix / ".pul-install"
    if prefix.is_symlink() or marker.is_symlink() or marker.read_text() != "pul-managed-v1":
        raise ValueError("unmanaged directory")


def install(verifier, pub, pin, version, commit, archive, proof, prefix):
    with tempfile.TemporaryDirectory(dir=prefix.parent) as d:
        temp = Path(d)
        key, snapshot, stage = temp/"pin", temp/"verified.zip", temp/"new"
        key.write_bytes(pub.read_bytes())
        if hashlib.sha256(key.read_bytes()).hexdigest() != pin:
            raise ValueError("unexpected release key")
        if archive.stat().st_size > 128 << 20:
            raise ValueError("oversize package")
        shutil.copyfile(archive, snapshot)
        subprocess.run([verifier,"release","verify",version,commit,target(),snapshot,proof,key],check=True)
        stage.mkdir()
        with zipfile.ZipFile(snapshot) as z:
            for name in z.namelist():
                dest = stage/name
                if not dest.resolve().is_relative_to(stage.resolve()) or ".." in name.split("/"):
                    raise ValueError("invalid member")
                dest.parent.mkdir(parents=True,exist_ok=True)
                with dest.open("xb") as f, z.open(name) as src:
                    shutil.copyfileobj(src,f)
        exe = "pul.exe" if os.name == "nt" else "pul"
        (stage/exe).chmod(0o755)
        (stage/".pul-install").write_text("pul-managed-v1")
        old = prefix.with_name(prefix.name+".previous")
        if old.exists() or old.is_symlink():
            raise ValueError("recover previous installation first")
        if prefix.exists():
            managed(prefix)
            prefix.rename(old)
        try:
            stage.rename(prefix)
        except OSError:
            if old.exists():
                old.rename(prefix)
            raise
        if old.exists():
            shutil.rmtree(old)
        return prefix/exe


def uninstall(prefix):
    managed(prefix)
    shutil.rmtree(prefix)


def brew_test(prefix, work):
    # An isolated local tap. The content hash binds the verified payload.
    env = dict(os.environ, HOMEBREW_NO_AUTO_UPDATE="1", HOMEBREW_NO_ANALYTICS="1",
               HOMEBREW_NO_INSTALL_CLEANUP="1")
    def brew(*args):
        return subprocess.check_output(["brew",*args],env=env,text=True).strip()
    tap = "pulf22/local"
    package = tap+"/pul-f22"
    archive = Path(shutil.make_archive(str(work/"pul-f22-1.1.0"),"gztar",prefix))
    sha = hashlib.sha256(archive.read_bytes()).hexdigest()
    brew("tap-new",tap)
    try:
        formula = Path(brew("--repository",tap))/"Formula/pul-f22.rb"
        formula.parent.mkdir(exist_ok=True)
        formula.write_text(f'''class PulF22 < Formula
  desc "PUL local installation qualification"
  homepage "https://github.com/rastogivaibhav/PUL"
  url "{archive.as_uri()}"
  version "1.1.0"
  sha256 "{sha}"
  def install
    bin.install "pul"
    pkgshare.install "THIRD_PARTY_NOTICES.md", "LICENSE"
    pkgshare.install "LINKED-LICENSES.txt", "linked-licenses.json" if File.exist?("LINKED-LICENSES.txt")
    pkgshare.install "pul-integrations", "third_party" if File.directory?("pul-integrations")
  end
end
''')
        brew("install","--build-from-source",package)
        try:
            installed = Path(brew("--prefix",package))/"bin/pul"
            subprocess.run([sys.executable,ROOT/"tests/cli/f09_smoke.py",installed],check=True)
        finally:
            brew("uninstall",package)
    finally:
        brew("untap",tap)


def quickstart(args, work):
    doc = (ROOT/"docs/F22_START.md").read_text()
    command = doc.split("~~~text\n")[1].split("\n~~~")[0]
    assert command == "python -B scripts/release/native.py"
    env = dict(os.environ)
    env.update(zip(("VERIFIER","PUBLIC","PIN","VERSION","COMMIT","ARCHIVE","PROOF","PREFIX"),map(str,args)))
    subprocess.run([sys.executable,*command.split()[1:]],env=env,check=True,timeout=270)


if __name__ == "__main__":
    e = os.environ
    if sys.argv[1:] == ["uninstall"]:
        uninstall(Path(e["PREFIX"]))
    else:
        exe = install(Path(e["VERIFIER"]),Path(e["PUBLIC"]),e["PIN"],e["VERSION"],
                      e["COMMIT"],Path(e["ARCHIVE"]),Path(e["PROOF"]),Path(e["PREFIX"]))
        bundled = Path(__file__).with_name("f09_smoke.py")
        smoke = bundled if bundled.is_file() else ROOT/"tests/cli/f09_smoke.py"
        subprocess.run([sys.executable,"-I","-B",smoke,exe,"--sdk"],check=True)
