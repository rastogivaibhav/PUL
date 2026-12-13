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
import sys

sys.dont_write_bytecode = True
from distribution import evidence_files, verified_tree
from images import qualify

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
    if not re.fullmatch(r"[0-9]+\.[0-9]+\.[0-9]+(?:-[a-zA-Z0-9.-]+)?", args.version):
        raise SystemExit("invalid release version")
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
        fresh = work / "source"
        run("git","clone","--no-local","--no-checkout",str(root),str(fresh),cwd=work)
        run("git","checkout","--detach",args.commit,cwd=fresh)
        workflow = os.environ.get("GITHUB_WORKFLOW_REF","local") + "@" + args.commit
        def build(target, path, rebuild=False):
            goos, goarch = target.split("-")
            actual = dict(env, GOOS=goos, GOARCH=goarch)
            cmd = ["go", "build", "-trimpath", "-buildvcs=false", "-mod=readonly", "-ldflags=-buildid=", "-o", str(path)]
            if rebuild:
                cmd.append("-a")
            if rebuild:
                actual["GOCACHE"] = str(work/"independent-cache")
            run(*cmd, "./cmd/pul", cwd=fresh if rebuild else root, env=actual)
            info = run("go", "version", "-m", str(path), cwd=root, env=env)
            if "GOOS=" + goos not in info or "GOARCH=" + goarch not in info:
                raise RuntimeError("compiled binary target mismatch")
        host = work / "pul"
        build("linux-amd64", host)
        rebuilt = work / "pul-rebuilt"
        build("linux-amd64", rebuilt, rebuild=True)
        if host.read_bytes() != rebuilt.read_bytes():
            raise RuntimeError("native binary rebuild mismatch")
        print("F22 native binary full rebuild byte-identical", flush=True)
        private, public = work / "ci-release.key", out / "CI-ONLY-release.pub"
        run(str(host), "release", "keygen", str(private), str(public), cwd=root, env=env)
        stage = work / "stage"
        stage.mkdir()
        for name in ("README.md", "THIRD_PARTY_NOTICES.md", "third_party/aci/LICENSE"):
            (stage / name).parent.mkdir(exist_ok=True, parents=True)
            shutil.copyfile(root / name, stage / name)
        shutil.copytree(root / "pul-integrations", stage / "pul-integrations")
        for target in TARGETS:
            binary = host if target == "linux-amd64" else work / ("pul-" + target)
            if binary != host:
                build(target, binary)
            second = rebuilt if binary == host else work / "second"
            if binary != host:
                build(target, second, rebuild=True)
            if binary.read_bytes() != second.read_bytes():
                raise RuntimeError("target binary rebuild mismatch: " + target)
            info = run("go", "version", "-m", str(binary), cwd=root, env=env)
            evidence_files(stage, binary, info, args.commit, target, args.version, root, workflow)
            archive = out / ("pul-" + args.version + "-" + target + ".zip")
            proof = archive.with_suffix(".zip.sig.json")
            meta = [args.version, args.commit, target]
            run(str(host), "release", "bundle-evidence", *meta, str(binary), str(stage), str(archive), cwd=root, env=env)
            run(str(host), "release", "sign", *meta, str(archive), str(private), str(proof), cwd=root, env=env)
            run(str(rebuilt), "release", "verify", *meta, str(archive), str(proof), str(public), cwd=root, env=env)
            repeated = work / (target + "-repeated.zip")
            evidence_files(fresh, second, run("go", "version", "-m", str(second), cwd=fresh, env=env),
                           args.commit, target, args.version, fresh, workflow)
            run(str(rebuilt), "release", "bundle-evidence", *meta, str(second), str(fresh), str(repeated), cwd=fresh, env=env)
            if repeated.read_bytes() != archive.read_bytes():
                raise RuntimeError("target release archive rebuild mismatch: " + target)
            if target.startswith("linux-"):
                context = work / ("context-"+target)
                verified_tree(archive, args.commit, args.version, rebuilt, public, proof, context, target)
                qualify(root,work,context,target.split("-")[1],args.commit,args.version,workflow)
            if binary == host:
                # Extract only the already verified fixed executable member.
                installed = work / "installed-pul"
                with zipfile.ZipFile(archive) as zf, installed.open("xb") as dst:
                    with zf.open("pul") as src:
                        shutil.copyfileobj(src, dst)
                installed.chmod(0o700)
                subprocess.run(["python3", str(root / "tests/cli/f09_smoke.py"), str(installed)], cwd=root, env=env, check=True)
            print("F22 verified target=" + target, flush=True)
        subprocess.run(["python3", "-B", root / "tests/cli/f22_distribution.py", out,
                        args.commit, args.version, rebuilt], cwd=root, env=env, check=True)
        subprocess.run(["docker","image","rm","pul:f22-ci"],check=True)
    with (out/"SHA256SUMS").open("x") as checksums:
        for item in sorted(out.iterdir()):
            if item.name != "SHA256SUMS":
                checksums.write(hashlib.sha256(item.read_bytes()).hexdigest()+"  "+item.name+"\n")
    if run("git", "status", "--porcelain", "--untracked-files=all", cwd=root):
        raise RuntimeError("build changed source checkout")
    print("F22 controlled build qualification complete; signatures are CI fixtures only")

if __name__ == "__main__":
    main()
