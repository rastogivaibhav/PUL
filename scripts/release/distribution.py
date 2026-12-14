"""Offline package preparation and aggregate-only developer pilot reporting."""
import collections
import hashlib
import json
import os
from pathlib import Path
import shutil
import subprocess
import sys
import tempfile
import zipfile
from package_notices import collect as collect_notices


def summarize(rows):
    feedback = collections.Counter()
    activated = installed = fast = returned = paid = total = 0
    flags = {"consent", "installed", "activated", "returned", "paid"}
    for row in rows:
        if (type(row) is not dict or set(row) != flags | {"seconds", "feedback"}
                or any(type(row[k]) is not bool for k in flags)
                or not row["consent"] or row["feedback"] not in
                ("none", "install", "docs", "integration", "trust", "pricing")
                or row["activated"] > row["installed"] or row["returned"] > row["activated"]):
            raise ValueError("invalid or nonconsenting pilot record")
        seconds = row["seconds"]
        if row["activated"]:
            if type(seconds) is not int or seconds < 0:
                raise ValueError("invalid elapsed time")
            fast += seconds <= 300
        elif seconds is not None:
            raise ValueError("activation time without activation")
        total += 1
        installed += row["installed"]
        activated += row["activated"]
        returned += row["returned"]
        paid += row["paid"]
        feedback[row["feedback"]] += 1
    return dict(participants=total, installed=installed, activated=activated,
                activation_rate=activated / total if total else None,
                within_5m=fast, returned=returned, paid=paid, feedback=dict(feedback))


def evidence_files(stage, binary, info, commit, target, version, source, workflow, timestamp, ldflags):
    sha = lambda path: hashlib.sha256(path.read_bytes()).hexdigest()
    components = []
    for line in info.splitlines():
        fields = line.split()
        if fields and fields[0] == "=>":
            raise ValueError("unreviewed dependency replacement")
        if fields and fields[0] == "dep":
            components.append(dict(type="library", name=fields[1], version=fields[2]))
    if not components:
        raise ValueError("empty Go dependency inventory")
    go = info.splitlines()[0].split()[-1]
    components.append(dict(type="framework", name="Go", version=go))
    digest = sha(binary)
    app = dict(type="application", name="pul", version=version,
               hashes=[dict(alg="SHA-256", content=digest)])
    bom = stage / "sbom.cdx.json"
    bom.write_text(json.dumps(dict(bomFormat="CycloneDX", specVersion="1.6", version=1,
                                   metadata=dict(component=app), components=components),
                              sort_keys=True))
    notice_digest, inventory_digest = collect_notices(stage, source, components)
    provenance = dict(commit=commit, target=target, go=go, sha256=digest,
                      noticesSHA256=notice_digest, licenceInventorySHA256=inventory_digest,
                      workflow=workflow, goSumSHA256=sha(source/"go.sum"), rebuild="fresh-clone",
                      sbomSHA256=sha(bom), version=version, cgo=False,
                      timestamp=timestamp, clean=True, preview=True,
                      flags=["-trimpath", "-buildvcs=false", "-mod=readonly", ldflags])
    (stage / "provenance.json").write_text(json.dumps(provenance, sort_keys=True))


def verified_tree(archive, commit, version, verifier, key, signature, root, target="linux-amd64"):
    # Snapshot first so replacement of the input cannot race verification.
    with tempfile.TemporaryDirectory() as scratch:
        snapshot = Path(scratch) / "input.zip"
        with archive.open("rb") as src, snapshot.open("xb") as dst:
            for chunk in iter(lambda: src.read(1048576), b""):
                if dst.tell() + len(chunk) > 128 << 20:
                    raise ValueError("archive too large")
                dst.write(chunk)
        subprocess.run([verifier, "release", "verify", version, commit, target,
                        snapshot, signature, key], check=True)
        with zipfile.ZipFile(snapshot) as z:
            for name in z.namelist():
                dest = root / ("usr/bin/pul" if name == "pul" else "usr/share/pul/" + name)
                if not dest.resolve().is_relative_to(root.resolve()) or ".." in name.split("/"):
                    raise ValueError("invalid member")
                dest.parent.mkdir(parents=True, exist_ok=True)
                with z.open(name) as src, dest.open("xb") as dst:
                    shutil.copyfileobj(src, dst)
                dest.chmod(0o755 if name == "pul" else 0o644)


def package(archive, commit, version, verifier, key, signature, output, revision):
    if type(revision) is not int or revision < 1:
        raise ValueError("invalid package revision")
    with tempfile.TemporaryDirectory() as scratch:
        root = Path(scratch) / "package"
        verified_tree(archive, commit, version, verifier, key, signature, root)
        (root / "DEBIAN").mkdir()
        (root / "DEBIAN/control").write_text(
            f"Package: pul\nVersion: {version}-{revision}\nArchitecture: amd64\n"
            "Maintainer: PUL CI <ci@example.invalid>\nDescription: PUL offline qualification\n")
        subprocess.run(["dpkg-deb", "-Znone", "--build", root,
                        Path(scratch) / "pul.deb"], check=True, env=dict(os.environ, SOURCE_DATE_EPOCH="1"))
        with output.open("xb") as dst, (Path(scratch) / "pul.deb").open("rb") as src:
            shutil.copyfileobj(src, dst)


if __name__ == "__main__":
    sys.exit("Use cohort.py with the consent and withdrawal schema in docs/F22_OPERATIONS.md")
