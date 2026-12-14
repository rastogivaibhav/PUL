"""Run from the checkout with python3 -B. All package state is disposable."""
import hashlib
import json
import pathlib
import subprocess
import sys
import tempfile
import time
import zipfile

ROOT = pathlib.Path(__file__).resolve().parents[2]
sys.path.insert(0, str(ROOT / "scripts/release"))


def evidence(archive, commit, target):
    with zipfile.ZipFile(archive) as z:
        binary = "pul.exe" if target.startswith("windows") else "pul"
        digest = hashlib.sha256(z.read(binary)).hexdigest()
        bom = json.loads(z.read("sbom.cdx.json"))
        proof = json.loads(z.read("provenance.json"))
        assert bom["bomFormat"] == "CycloneDX" and bom["specVersion"] == "1.6"
        assert any(c["name"] == "modernc.org/sqlite" for c in bom["components"])
        assert bom["metadata"]["component"]["hashes"][0]["content"] == digest
        assert proof["commit"] == commit and proof["target"] == target
        assert proof["workflow"] and proof["goSumSHA256"] == hashlib.sha256((ROOT/"go.sum").read_bytes()).hexdigest()
        assert proof["rebuild"] == "fresh-clone"
        assert proof["sha256"] == digest and proof["go"].startswith("go1.")
        assert proof["sbomSHA256"] == hashlib.sha256(z.read("sbom.cdx.json")).hexdigest()


def lifecycle(archive, commit, version, verifier, key, signature, work):
    import trust
    offline = trust.generate(work/"encrypted.pem", b"disposable offline test")
    signed, public = trust.zip_sign(offline, archive, version, commit, "linux-amd64", work)
    subprocess.run([verifier,"release","verify",version,commit,"linux-amd64",
                    archive,signed,public],check=True)
    from distribution import package
    start = time.monotonic()
    root = work / "root"
    root.mkdir()
    exe = root / "usr/bin/pul"
    state = root / "home/user/data"
    state.parent.mkdir(parents=True)
    state.write_text("keep")
    dpkg = ["dpkg", "--force-not-root", "--log=" + str(work / "dpkg.log"), "--root=" + str(root)]
    bad = work / "bad.sig"
    bad.write_bytes(b"{}")
    try:
        package(archive, commit, version, verifier, key, bad, work / "bad.deb", 1)
    except subprocess.CalledProcessError:
        assert not (work / "bad.deb").exists()
    else:
        raise AssertionError("invalid signature accepted")
    for revision in (1, 2, 1):
        deb = work / f"pul-{revision}.deb"
        if not deb.exists():
            package(archive, commit, version, verifier, key, signature, deb, revision)
        subprocess.run([*dpkg, "--install", deb], check=True)
        installed = subprocess.check_output(["dpkg-query", "--root=" + str(root),
                                             "-W", "-f=${Version}", "pul"], text=True)
        assert installed == f"{version}-{revision}" and exe.is_file()
        expected = sorted(p.relative_to(ROOT).as_posix() for p in (ROOT/"pul-integrations").glob("*/pul.manifest.json"))
        share = root / "usr/share/pul"
        assert sorted(p.relative_to(share).as_posix() for p in (share/"pul-integrations").glob("*/pul.manifest.json")) == expected
        assert (share/"third_party/aci/LICENSE").is_file() == bool(expected)
        for name in ("LINKED-LICENSES.txt","linked-licenses.json"):
            with zipfile.ZipFile(archive) as z:
                assert (share/name).read_bytes() == z.read(name)
        subprocess.run([sys.executable, ROOT / "tests/cli/f09_smoke.py", exe],
                       check=True, timeout=240)
        if revision == 1 and not (work / "pul-2.deb").exists():
            elapsed = time.monotonic() - start
            print(f"F22 local install through offline smoke {elapsed:.2f}s", flush=True)
            assert elapsed < 300
    subprocess.run([*dpkg, "--purge", "pul"], check=True)
    assert not exe.exists() and not (root / "usr/share/pul").exists()
    assert state.read_text() == "keep"


def pilots():
    from distribution import summarize
    assert summarize([])["activation_rate"] is None
    row = dict(consent=True, installed=True, activated=True, seconds=280,
               returned=False, paid=False, feedback="docs")
    result = summarize([row, dict(row, activated=False, seconds=None, feedback="install")])
    assert result["activation_rate"] == .5 and result["within_5m"] == 1
    assert result["paid"] == 0 and result["feedback"]["install"] == 1
    for invalid in [dict(row, consent=False), dict(row, email="unexpected"),
                    dict(row, seconds=-1), dict(row, installed=False),
                    dict(row, feedback="free text"), dict(row, paid=1)]:
        try:
            summarize([invalid])
        except ValueError:
            continue
        raise AssertionError("invalid observation accepted")


if __name__ == "__main__":
    pilots()
    if len(sys.argv) > 1:
        out, commit, version, verifier = sys.argv[1:]
        out = pathlib.Path(out)
        for target in ("linux-amd64", "linux-arm64", "darwin-amd64", "darwin-arm64", "windows-amd64"):
            archive = out / f"pul-{version}-{target}.zip"
            evidence(archive, commit, target)
        archive = out / f"pul-{version}-linux-amd64.zip"
        with tempfile.TemporaryDirectory() as temp:
            lifecycle(archive, commit, version, verifier, out / "CI-ONLY-release.pub",
                      archive.with_suffix(".zip.sig.json"), pathlib.Path(temp))
        subprocess.run(["docker", "run", "--rm", "--network=none", "--read-only",
                        "--tmpfs", "/work:uid=65532,gid=65532,mode=0700", "pul:f22-ci",
                        "init", "--operator-token-file", "/work/operator.token"], check=True)
