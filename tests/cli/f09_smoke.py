"""Native binary smoke; no provider calls, no Go executable on runtime PATH."""
import json
import os
import pathlib
import socket
import subprocess
import sys
import tempfile
import time

binary = pathlib.Path(sys.argv[1]).resolve()
with tempfile.TemporaryDirectory(prefix="pul-f09-") as work:
    root = pathlib.Path(work)
    env = {k: v for k, v in os.environ.items() if not k.startswith("PUL_")}
    env.update({"PUL_DB_DSN": str(root / "pul.sqlite"), "PUL_STATE": str(root / "legacy.json"),
                "PUL_SECRETS": str(root / "secrets.json"), "PATH": str(root)})
    def run(*args, role=None, expected=0):
        actual = dict(env)
        if role == "operator":
            actual["PUL_ADMIN_TOKEN_FILE"] = str(root / "operator.token")
        elif role == "app":
            actual["PUL_APP_TOKEN_FILE"] = str(root / "app.token")
        result = subprocess.run([str(binary), *args], env=actual, cwd=root, capture_output=True,
                                text=True, timeout=20)
        if result.returncode != expected:
            raise RuntimeError(f"command {args[0]} exit {result.returncode}, expected {expected}")
        for name in ("operator.token", "app.token"):
            path = root / name
            if path.exists():
                token = path.read_text().strip()
                if token and (token in result.stdout or token in result.stderr):
                    raise RuntimeError("token disclosed by command")
        return result.stdout
    run("init", "--operator-token-file", str(root / "operator.token"))
    assert (root / "pul.sqlite").is_file()
    # Exercise a real inherited pipe, not a Go-created pollable pipe.
    fixture = "fixture-offline-only"
    imported = subprocess.run([str(binary), "connector", "auth", "set", "github", "--stdin"],
                              input=json.dumps({"token": fixture}), env=env, cwd=root,
                              capture_output=True, text=True, timeout=10)
    if imported.returncode != 0 or fixture in imported.stdout or fixture in imported.stderr:
        raise RuntimeError("protected inherited pipe failed or disclosed fixture credential")
    # An inherited pipe whose writer never closes must not hang onboarding.
    stalled = subprocess.Popen([str(binary), "connector", "auth", "set", "github", "--stdin"],
                               env=env, cwd=root, stdin=subprocess.PIPE,
                               stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
    try:
        if stalled.wait(timeout=9) == 0:
            raise RuntimeError("open credential pipe unexpectedly accepted")
    finally:
        if stalled.poll() is None:
            stalled.kill()
            stalled.wait(timeout=5)
        if stalled.stdin is not None:
            stalled.stdin.close()
    with socket.socket() as listener:
        listener.bind(("127.0.0.1", 0))
        port = listener.getsockname()[1]
    env["PUL_URL"] = f"http://127.0.0.1:{port}"
    unavailable = json.loads(run("doctor", "--json", expected=7))
    assert any(c["id"] == "runtime" and c["status"] == "fail" for c in unavailable["checks"])
    server_env = dict(env, PUL_ADMIN_TOKEN_FILE=str(root / "operator.token"))
    with (root / "runtime.log").open("w+") as log:
        process = subprocess.Popen([str(binary), "start", f"127.0.0.1:{port}"], env=server_env,
                                   cwd=root, stdout=log, stderr=log)
        try:
            deadline = time.monotonic() + 20
            while time.monotonic() < deadline:
                if process.poll() is not None:
                    raise RuntimeError("runtime exited before readiness")
                status = subprocess.run([str(binary), "status"], env=env, cwd=root,
                                        capture_output=True, timeout=6)
                if status.returncode == 0:
                    break
                time.sleep(.25)
            else:
                raise RuntimeError("runtime readiness timeout")
            report = json.loads(run("doctor", "--json"))
            assert all(c["status"] != "fail" for c in report["checks"])
            run("app", "register", "smoke", "--token-file", str(root / "app.token"), role="operator")
            assert (root / "app.token").read_text().startswith("pul_")
            # No grant, so request is denied before provider dispatch.
            denied = json.loads(run("run", "economics.ons.datasets", "--app", "app_smoke",
                                    role="app", expected=3))
            assert denied["providerEffect"] == "not_attempted"
            if "--sdk" in sys.argv:
                if pathlib.Path(__file__).resolve().parent.name == "cli":
                    sys.path.insert(0, str(pathlib.Path(__file__).resolve().parents[2]/"sdk/python"))
                from pul_client import Client
                client = Client(env["PUL_URL"], "app_smoke", (root/"app.token").read_text().strip())
                result = client.execute("economics.ons.datasets", "", {}, "f22-first-operation")
                assert not result.confirmed and result.provider_effect == "not_attempted"
                assert client.execution(result.receipt_id).provider_effect == "not_attempted"
                operation = "repo.github.create_issue"
                run("app", "grant", "app_smoke", operation, "--approval-required", role="operator")
                issue = {"owner":"rastogivaibhav","repo":"AgenticCommerceOS","title":"Offline checkout review"}
                blocked = client.execute(operation, "", issue, "f22-missing-connection")
                assert blocked.http_status == 403 and blocked.error_code == "approval_connection_required"
                assert not blocked.approval_id and blocked.provider_effect == "not_attempted"
                assert client.execute(operation, "", issue, "f22-missing-connection").receipt_id == blocked.receipt_id
            run("run", "economics.ons.datasets", "--app", "app_smoke", "--unknown", role="app", expected=2)
            run("stop", role="app", expected=3)
            run("stop", role="operator")
            assert process.wait(timeout=20) == 0
        finally:
            if process.poll() is None:
                process.terminate()
                try:
                    process.wait(timeout=5)
                except subprocess.TimeoutExpired:
                    process.kill()
                    process.wait(timeout=5)
        log.seek(0)
        content = log.read()
        for name in ("operator.token", "app.token"):
            if (root / name).exists() and (root / name).read_text().strip() in content:
                raise RuntimeError("runtime log disclosed credential")
print("F09 native binary smoke PASS: init, offline doctor, start/readiness, protected token, denied run, argument exit, scoped stop")
