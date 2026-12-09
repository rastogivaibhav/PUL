"""Acceptance helpers: assert real traffic and package only non-sensitive evidence."""
import argparse
import hashlib
import json
import os
import re
import shutil
import sys
from pathlib import Path

MAIN = (
    "PASS actual AGS control plane readiness and DB startup",
    "PASS real agent registration and compiled governance envelope",
    "PASS real AGS decision -> running PUL -> signed Revolut GET /accounts -> correlated ledger and receipt",
    "PASS actual banking route ESCALATE with ledger record; no dispatch",
    "PASS actual banking route DENY with ledger record; no dispatch",
    "PASS real enforcement state revocation and verified hash chain",
    "PASS post-quarantine decision independently present in ledger",
)
RESTART = "PASS persisted agent quarantine, prior decisions and verified ledger after process restart"


def require(condition, message):
    if not condition:
        raise RuntimeError(message)


def verify_dispatch(path):
    lines = Path(path).read_text().splitlines()
    require(lines == ["POST /v1/execute 200"],
            "AGS-to-PUL TLS proxy must record exactly one successful dispatch, including after quarantine and restart")
    print("PASS exactly one AGS dispatch; no blocked decision reached PUL", flush=True)


def verify_unsigned():
    import uuid
    import httpx

    # Direct isolated loopback probe, separate from the AGS TLS proxy.
    # Valid app bearer alone must be insufficient; never send a signing grant.
    url = os.environ["PUL_ACCEPTANCE_URL"]
    require(url == "http://127.0.0.1:18080", "unsigned probe only allowed on isolated CI PUL")
    payload = {"operation": "banking.revolut.accounts", "input": {},
               "caller": {"app": os.environ["AGS_PUL_APP_ID"], "agent": os.environ["AGS_PUL_AGENT_ID"]},
               "idempotencyKey": str(uuid.uuid4())}
    response = httpx.post(url + "/v1/execute", json=payload,
                         headers={"Authorization": "Bearer " + os.environ["AGS_PUL_APP_TOKEN"]},
                         timeout=10, trust_env=False)
    require(response.status_code == 403, "unsigned banking request not rejected")
    result = response.json()
    require(result.get("error") == "AGS signed execution grant required" and result.get("receiptId"),
            "unsigned request rejected for unexpected reason or missing denial receipt")
    receipts = httpx.get(url + "/v1/receipts", headers={"X-PUL-Admin-Token": os.environ["PUL_ADMIN_TOKEN"]},
                         timeout=10, trust_env=False)
    require(receipts.status_code == 200, "unsigned rejection receipt unavailable")
    require(any(r["id"] == result["receiptId"] and r["policyDecision"] == "deny"
                and r["policyReason"] == "AGS signed execution grant required" for r in receipts.json()),
            "unsigned rejection not durably recorded")
    # Only a fixed marker, never the request, response, tokens or receipt payload.
    marker = Path(os.environ["RUNNER_TEMP"]) / "banking-unsigned.txt"
    marker.write_text("PASS direct unsigned banking request rejected and receipted\n")
    print(marker.read_text().strip(), flush=True)


def package(args):
    require(all(re.fullmatch(r"[a-f0-9]{40}", rev) for rev in (args.ags_revision, args.pul_revision)),
            "invalid revision")
    require(re.fullmatch(r"sha256:[a-f0-9]{64}", args.image_id), "invalid AGS image ID")
    main = Path(args.main).read_text().splitlines()
    restart = Path(args.restart).read_text().splitlines()
    require(all(main.count(m) == 1 for m in MAIN), "missing or duplicate main acceptance evidence")
    require(restart.count(RESTART) == 1, "missing restart evidence")
    verify_dispatch(args.dispatch)
    unsigned = Path(os.environ["RUNNER_TEMP"]) / "banking-unsigned.txt"
    require(unsigned.read_text().strip() == "PASS direct unsigned banking request rejected and receipted",
            "unsigned probe evidence missing")
    out = Path(args.output)
    out.mkdir(parents=True, exist_ok=False)
    binary = out / "pul-linux-amd64"
    shutil.copyfile(args.binary, binary)
    binary.chmod(0o755)
    binary_sha = hashlib.sha256(binary.read_bytes()).hexdigest()
    manifest = {
        "release": "governed-banking-sandbox-rc.1",
        "status": "sandbox-acceptance-passed",
        "scope": "read-only Revolut Business Sandbox account listing",
        "ags_revision": args.ags_revision,
        "pul_revision": args.pul_revision,
        "ags_local_image_id": args.image_id,
        "pul_binary": {"file": binary.name, "sha256": binary_sha, "platform": "linux/amd64"},
        "workflow_run": "https://github.com/" + os.environ["GITHUB_REPOSITORY"] + "/actions/runs/" + os.environ["GITHUB_RUN_ID"],
        "workflow_attempt": int(os.environ["GITHUB_RUN_ATTEMPT"]),
        "checks": list(MAIN) + [RESTART, "PASS exactly one AGS dispatch; no blocked decision reached PUL",
                                unsigned.read_text().strip(), "PASS PostgreSQL Alembic revision 007_runtime_schema"],
        "limitations": ["isolated CI, not a deployed service", "no live permitted balance test",
                        "no payments or production access", "provider signature enforcement not independently proved",
                        "no production SLA, static-analysis or security-scan certification",
                        "AGS image is identified by local image ID, not distributed in this bundle"],
    }
    (out / "manifest.json").write_text(json.dumps(manifest, indent=2) + "\n")
    (out / "SHA256SUMS").write_text(binary_sha + "  " + binary.name + "\n")
    shutil.copyfile("docs/governed-banking-release.md", out / "README.md")
    print("PASS packaged sanitized release evidence and checksummed PUL binary", flush=True)


def main():
    parser = argparse.ArgumentParser()
    commands = parser.add_subparsers(dest="command", required=True)
    dispatch = commands.add_parser("verify-dispatch")
    dispatch.add_argument("path")
    commands.add_parser("verify-unsigned")
    build = commands.add_parser("package")
    for name in ("main", "restart", "dispatch", "binary", "ags-revision", "pul-revision", "image-id", "output"):
        build.add_argument("--" + name, required=True)
    args = parser.parse_args()
    if args.command == "verify-dispatch":
        verify_dispatch(args.path)
    elif args.command == "verify-unsigned":
        verify_unsigned()
    else:
        package(args)


if __name__ == "__main__":
    main()
