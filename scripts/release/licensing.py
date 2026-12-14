"""D01. Inventory is safe to run on PRs. Strict mode refuses unresolved rights."""
import argparse
import hashlib
import json
from pathlib import Path
import re
import subprocess
from review_lock import review
from package_notices import APACHE_PATH, apache_terms

ROOT = Path(__file__).resolve().parents[2]


def run(*args):
    return subprocess.check_output(args, cwd=ROOT, text=True).strip()


def inventory(scan_modules):
    tracked = run("git", "ls-files").splitlines()
    rows = []

    def add(component, origin, holder, licence, scope, notices, source_offer,
            decision, action, evidence):
        rows.append(dict(component=component, origin=origin, holder=holder,
                         licence=licence, distribution=scope, notice=notices,
                         source_offer=source_offer, compatibility=decision,
                         action=action, evidence=evidence))

    first = [p for p in tracked if not p.startswith(("third_party/", "pul-integrations/"))]
    if hashlib.sha256((ROOT/"LICENSE").read_text(encoding="utf-8").encode()).hexdigest() != (
            "be2f61fe3a2a36bc0ecbf8c8c7f477052d55b567451ccd62590be5482dab4ed1"):
        raise ValueError("review changes to the PUL MIT licence")
    add("PUL including docs, examples, fixtures, schemas, tools and SDKs",
        "aa68894, 1a08341 and subsequent history", "Vaibhav Rastogi", "MIT",
        "source and binary", "include LICENSE", "none", "approved",
        "Owner confirmed complete rights and authorised public release on 2026-12-14; third-party obligations remain separate",
        ["docs/PUL_NEXT_F00_BASELINE.md", "docs/RECOVERY-2026-12-09.md", *first])
    aci = [p for p in tracked if p.startswith("pul-integrations/")]
    if aci:
        if hashlib.sha256((ROOT/"third_party/aci/LICENSE").read_bytes()).hexdigest() != (
                "62668700014f302a0a3b4e5f59cfa7f19fc2c0adcbb373ce7d9f58a2bb268298"):
            raise ValueError("missing ACI materials")
        if "Apache License" not in (ROOT/"third_party/aci/LICENSE").read_text() or \
                "ACI" not in (ROOT/"THIRD_PARTY_NOTICES.md").read_text():
            raise ValueError("missing attribution")
        add("ACI catalogue", "aipotheosis-labs/aci", "Aipotheosis Labs (Aipolabs Ltd)",
            "Apache-2.0", "transformed manifests", "retain licence and change notices",
            "none identified", "review", "Verify original revision and upstream NOTICE",
            ["THIRD_PARTY_NOTICES.md", "third_party/aci/LICENSE", *aci])
    apache_terms(ROOT)
    add("Apache-2.0 licence supplement", "SPDX license-list-data v3.28.0", "Apache Software Foundation",
        "Apache-2.0 licence text", "native ZIP notice corpus", "retain verbatim terms", "none",
        "approved", "Include with YAML licence and NOTICE", [APACHE_PATH])
    for name in tracked:
        if name.startswith("third_party/") and name not in {"third_party/aci/LICENSE", APACHE_PATH}:
            raise ValueError("unreviewed third-party path " + name)
        if name.endswith("/package-lock.json"):
            for package, meta in json.loads((ROOT/name).read_text())["packages"].items():
                if package:
                    add(package+"@"+meta["version"], "npm", "see upstream",
                        meta.get("license", "NOASSERTION"), "outside native ZIP",
                        "review before SDK distribution", "review", "review",
                        "Exclude npm packages from native release", [name])
    modules = re.findall(r"(?m)^\s*([^\s]+)\s+(v[\w.+-]+)", (ROOT/"go.mod").read_text())
    if not modules:
        raise ValueError("empty dependency inventory")
    for module, version in modules + [("Go", run("go", "env", "GOVERSION") if scan_modules else
                                         (ROOT/"go.mod").read_text().splitlines()[2].split()[1])]:
        evidence = ["go.mod"]
        kinds = set()
        holders = set()
        if scan_modules:
            if module == "Go":
                folder = Path(run("go", "env", "GOROOT"))
            else:
                info = json.loads(run("go", "list", "-mod=readonly", "-m", "-json", module))
                if info["Version"] != version or "Replace" in info:
                    raise ValueError("module identity mismatch")
                folder = Path(info["Dir"])
            for path in sorted(folder.iterdir()):
                if path.is_file() and re.match(r"(?i)^(licen[cs]e|notice|copying|copyright|patents)", path.name):
                    evidence.append(path.name + " sha256=" + hashlib.sha256(path.read_bytes()).hexdigest())
                    text = path.read_text(errors="replace")
                    holders.update(line.strip()[:150] for line in text.splitlines()
                                   if line.lower().startswith("copyright "))
                    if "Permission is hereby granted, free of charge" in text:
                        kinds.add("MIT-like")
                    if "Redistribution and use in source and binary forms" in text:
                        kinds.add("BSD-like")
                    if "Apache License" in text and "Version 2.0" in text:
                        kinds.add("Apache-2.0-like")
        decision, action = review(module,version) if scan_modules else ("blocked","Exact notice evidence required")
        add(module+"@"+version, module, sorted(holders) or "see upstream",
            sorted(kinds) or "NOASSERTION", "potentially linked",
            "review and bundle required texts", "see reviewed scope", decision,
            action, evidence)
    return rows


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("--modules", action="store_true")
    parser.add_argument("--strict", action="store_true")
    args = parser.parse_args()
    rows = inventory(args.modules)
    print(json.dumps(rows, indent=2))
    if args.strict and (not args.modules or any(r["compatibility"] != "approved" for r in rows if r["distribution"] != "outside native ZIP")):
        raise SystemExit("D01 blocked: unresolved licensing evidence")
