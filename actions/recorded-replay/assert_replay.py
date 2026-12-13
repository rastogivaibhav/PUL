"""Assert an explicit recorded replay; never log input, token or response body."""
import json
import os
import pathlib
import re
import secrets
import sys
import urllib.error
import urllib.request

MAX = 1 << 20
FAILURES = {"fixture_timeout", "fixture_rate_limited", "fixture_provider_error",
            "fixture_malformed_response"}

class NoRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, req, fp, code, msg, headers, newurl):
        return None

def require(condition):
    if not condition:
        raise ValueError("assertion failed")

def unique(pairs):
    result = {}
    for key, value in pairs:
        require(key not in result)
        result[key] = value
    return result

def run():
    env = os.environ
    endpoint = env["PUL_REPLAY_ENDPOINT"]
    match = re.fullmatch(r"http://127[.]0[.]0[.]1:([0-9]{1,5})/?", endpoint)
    require(match is not None and 1 <= int(match[1]) <= 65535)
    token = env["PUL_REPLAY_APP_TOKEN"]
    app = env["PUL_REPLAY_APP"]
    operation = env["PUL_REPLAY_OPERATION"]
    connection = env["PUL_REPLAY_CONNECTION"]
    require(re.fullmatch(r"pul_[a-f0-9]{64}", token) is not None)
    require(re.fullmatch(r"[A-Za-z0-9][A-Za-z0-9_-]{0,127}", app) is not None)
    require(re.fullmatch(r"[a-z][a-z0-9_.-]{0,127}", operation) is not None)
    require(re.fullmatch(r"(github|gmail|slack):[a-z][a-z0-9_-]{0,63}", connection) is not None)
    expected = env["PUL_REPLAY_EXPECTED"]
    count = env.get("PUL_REPLAY_EXPECTED_COUNT", "")
    require(expected == "success" or expected in FAILURES)
    if expected == "success":
        require(re.fullmatch(r"[0-9]{1,7}", count) is not None and int(count) <= 1000000)
    else:
        require(count == "")
    root = pathlib.Path(env["GITHUB_WORKSPACE"]).resolve(strict=True)
    relative = pathlib.Path(env["PUL_REPLAY_REQUEST_FILE"])
    require(not relative.is_absolute())
    path = (root / relative).resolve(strict=True)
    require(path.is_relative_to(root) and path.is_file() and path.stat().st_size <= MAX)
    with path.open("rb") as stream:
        raw = stream.read(MAX+1)
    require(len(raw) <= MAX)
    value = json.loads(raw, object_pairs_hook=unique)
    require(isinstance(value, dict))
    body = json.dumps({"operation": operation, "connection": connection,
                       "input": value, "mode": "replay", "fixtureNamespace": "recorded",
                       "idempotencyKey": "f17-ci-" + secrets.token_hex(16)},
                      allow_nan=False, separators=(",", ":")).encode()
    require(len(body) <= MAX)
    req = urllib.request.Request(endpoint.rstrip("/") + "/v1/execute", data=body,
                                 headers={"Authorization":"Bearer "+token, "X-PUL-App":app,
                                          "Content-Type":"application/json"}, method="POST")
    opener = urllib.request.build_opener(urllib.request.ProxyHandler({}), NoRedirect())
    try:
        response = opener.open(req, timeout=30)
    except urllib.error.HTTPError as error:
        response = error
    with response:
        status = response.code
        require(status == (200 if expected == "success" else 422))
        raw = response.read(MAX+1)
    require(len(raw) <= MAX)
    result = json.loads(raw, object_pairs_hook=unique)
    require(result.get("status") == "simulated" and result.get("providerEffect") == "none_simulated"
            and result.get("mode") == "replay")
    out = result.get("output", {})
    require(out.get("source") == "recorded" and out.get("simulated") is True and out.get("mode") == "replay")
    if expected == "success":
        require(not result.get("errorCode") and type(out["result"]["count"]) is int
                and out["result"]["count"] == int(count))
    else:
        require(result.get("errorCode") == expected)
    print("PUL recorded replay assertion PASS; no live provider effect reported")

if __name__ == "__main__":
    try:
        run()
    except Exception:
        print("PUL recorded replay assertion failed", file=sys.stderr)
        sys.exit(1)
