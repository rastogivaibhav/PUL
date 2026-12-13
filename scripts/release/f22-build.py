"""Controlled F22 build qualification. No registry, publication or production key."""
import argparse
import hashlib
import os
import pathlib
import re
import shutil
import subprocess
import tempfile
import zipfile

TARGETS = ("linux-amd64", "linux-arm64", "darwin-amd64", "darwin-arm64", "windows-amd64")

def run(*args, cwd, env=None):
    return subprocess.check_output(args, cwd=cwd, env=env, text=True).strip()

def main():
    p = argparse.ArgumentParser()
    p.add_argument("--out", required=True, type=pathlib.Path)
    p.add_argument("--commit", required=True)
    p.add_argument("--version", required=True)
    args = p.parse_args()
    root = pathlib.Path(__file__).resolve().parents[2]
    out = args.out.resolve()
    if out.is_relative_to(root) or out.exists():
        raise SystemExit("output must be a new directory outside source checkout")
    if not re.fullmatch(r"[0-9a-f]{40}", args.commit) or run("git", "rev-parse", "HEAD", cwd=root) != args.commit:
        raise SystemExit("source commit mismatch")
    if run("git", "status", "--porcelain", "--untracked-files=all", cwd=root):
        raise SystemExit("source checkout is not clean")
    env = {k: v for k, v in os.environ.items() if not k.startswith(("GO", "PUL_"))}
    env.update(GOTOOLCHAIN="local", GOENV="off", GOWORK="off", GOFLAGS="", CGO_ENABLED="0", GOAMD64="v1", GOARM64="v8.0")
    version = re.search(r"(?m)^go ([0-9.]+)$", (root / "go.mod").read_text()).group(1)
    if run("go", "env", "GOVERSION", cwd=root, env=env) != "go" + version:
        raise SystemExit("pinned Go version mismatch")
    if run("go", "env", "GOHOSTOS", "GOHOSTARCH", cwd=root, env=env).split() != ["linux", "amd64"]:
        raise SystemExit("controlled release gate requires linux/amd64 builder")
    run("go", "mod", "verify", cwd=root, env=env)
    out.mkdir(mode=0o700)
    with tempfile.TemporaryDirectory(prefix="pul-release-") as work:
        work = pathlib.Path(work)
        def build(target, path, rebuild=False):
            goos, goarch = target.split("-")
            actual = dict(env, GOOS=goos, GOARCH=goarch)
            cmd = ["go", "build", "-trimpath", "-buildvcs=false", "-mod=readonly", "-ldflags=-buildid=", "-o", str(path)]
            if rebuild:
                cmd.append("-a")
            run(*cmd, "./cmd/pul", cwd=root, env=actual)
            info = run("go", "version", "-m", str(path), cwd=root, env=env)
            if "GOOS=" + goos not in info or "GOARCH=" + goarch not in info:
                raise RuntimeError("compiled binary target mismatch")
        host = work / "pul"
        build("linux-amd64", host)
        rebuilt = work / "pul-rebuilt"
        build("linux-amd64", rebuilt, rebuild=True)
        if hashlib.sha256(host.read_bytes()).digest() != hashlib.sha256(rebuilt.read_bytes()).digest():
            raise RuntimeError("native binary rebuild mismatch")
        print("F22 native binary full rebuild byte-identical", flush=True)
        private, public = work / "ci-release.key", out / "CI-ONLY-release.pub"
        run(str(host), "release", "keygen", str(private), str(public), cwd=root, env=env)
        for target in TARGETS:
            binary = host if target == "linux-amd64" else work / ("pul-" + target)
            if binary != host:
                build(target, binary)
            archive = out / ("pul-" + args.version + "-" + target + ".zip")
            proof = archive.with_suffix(".zip.sig.json")
            meta = [args.version, args.commit, target]
            run(str(host), "release", "bundle", *meta, str(binary), str(root), str(archive), cwd=root, env=env)
            run(str(host), "release", "sign", *meta, str(archive), str(private), str(proof), cwd=root, env=env)
            run(str(rebuilt), "release", "verify", *meta, str(archive), str(proof), str(public), cwd=root, env=env)
            if binary == host:
                repeated = work / "repeated.zip"
                run(str(rebuilt), "release", "bundle", *meta, str(rebuilt), str(root), str(repeated), cwd=root, env=env)
                if hashlib.sha256(repeated.read_bytes()).digest() != hashlib.sha256(archive.read_bytes()).digest():
                    raise RuntimeError("native release archive rebuild mismatch")
                # Extract only the already verified fixed executable member.
                installed = work / "installed-pul"
                with zipfile.ZipFile(archive) as zf, installed.open("xb") as dst:
                    with zf.open("pul") as src:
                        shutil.copyfileobj(src, dst)
                installed.chmod(0o700)
                subprocess.run(["python3", str(root / "tests/cli/f09_smoke.py"), str(installed)], cwd=root, env=env, check=True)
            print("F22 verified target=" + target, flush=True)
    if run("git", "status", "--porcelain", "--untracked-files=all", cwd=root):
        raise RuntimeError("build changed source checkout")
    print("F22 controlled build qualification complete; signatures are CI fixtures only")

if __name__ == "__main__":
    main()
