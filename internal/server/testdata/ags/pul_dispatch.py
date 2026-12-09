"""Server-owned, read-only AGS to PUL execution grants for Starling sandbox."""
from __future__ import annotations

import base64
import hashlib
import json
import os
import time
import uuid
from dataclasses import dataclass
from typing import Any
from urllib.parse import urlsplit

import httpx
from cryptography.hazmat.primitives.asymmetric.ed25519 import Ed25519PrivateKey

OPERATIONS = {
    "banking.starling.accounts": set(),
    "banking.starling.balance": {"account_uid"},
    "banking.starling.transactions": {"account_uid", "category_uid", "from", "to"},
}


def b64(raw: bytes) -> str:
    return base64.urlsafe_b64encode(raw).decode("ascii").rstrip("=")


def encode(value: dict[str, Any]) -> bytes:
    return json.dumps(value, sort_keys=True, separators=(",", ":"), allow_nan=False).encode()


@dataclass(frozen=True)
class Config:
    origin: str
    token: str
    tenant: str
    app: str
    agent: str
    caller_key_id: str
    signer: Ed25519PrivateKey


def config() -> Config:
    origin = os.environ.get("AGS_PUL_URL", "").rstrip("/")
    url = urlsplit(origin)
    names = [
        "AGS_PUL_APP_TOKEN", "AGS_PUL_TENANT", "AGS_PUL_APP_ID",
        "AGS_PUL_AGENT_ID", "AGS_PUL_CALLER_KEY_ID", "AGS_PUL_ED25519_PRIVATE_KEY",
    ]
    values = [os.environ.get(name, "") for name in names]
    if (
        url.scheme != "https" or not url.hostname or url.username or url.password
        or url.path or url.query or url.fragment or not all(values)
    ):
        raise ValueError("PUL sandbox dispatch not configured")
    raw = base64.b64decode(values[5] + "=" * (-len(values[5]) % 4), altchars=b"-_", validate=True)
    if len(raw) != 32 or b64(raw) != values[5]:
        raise ValueError("invalid Ed25519 signing seed")
    return Config(origin, *values[:5], Ed25519PrivateKey.from_private_bytes(raw))


def prepare(c: Config, operation: str, inputs: dict[str, Any]) -> dict[str, Any]:
    if operation not in OPERATIONS or set(inputs) != OPERATIONS[operation]:
        raise ValueError("unsupported banking operation or input")
    if any(not isinstance(v, str) or not v or len(v) > 100 for v in inputs.values()):
        raise ValueError("invalid banking input")
    return {
        "operation": operation,
        "input": dict(inputs),
        "caller": {"app": c.app, "agent": c.agent},
        "idempotencyKey": str(uuid.uuid4()),
    }


def grant(c: Config, payload: dict[str, Any], decision: dict[str, Any]) -> tuple[bytes, str]:
    verdict = decision.get("verdict")
    if verdict not in ("PERMIT", "PERMIT_LOG") or not decision.get("id"):
        raise PermissionError("governance did not permit execution")
    if decision.get("agent_id") != c.agent:
        raise PermissionError("decision agent mismatch")
    if payload["operation"] not in OPERATIONS or payload["caller"] != {"app": c.app, "agent": c.agent}:
        raise PermissionError("execution identity mismatch")
    raw = encode(payload)
    now = int(time.time())
    claims = encode({
        "iss": "ags-sovereign", "aud": "pul-starling-sandbox-v1", "tenant": c.tenant,
        "app": c.app, "agent": c.agent, "operation": payload["operation"],
        "decision_id": decision["id"], "verdict": verdict, "nonce": payload["idempotencyKey"],
        "body_sha256": hashlib.sha256(raw).hexdigest(), "iat": now, "exp": now + 30,
    })
    return raw, b64(claims) + "." + b64(c.signer.sign(claims))


async def dispatch(c: Config, raw: bytes, signed: str) -> dict[str, Any]:
    headers = {
        "Authorization": "Bearer " + c.token,
        "X-AGS-Execution-Grant": signed,
        "Content-Type": "application/json",
        "Accept": "application/json",
    }
    async with httpx.AsyncClient(timeout=20.0, follow_redirects=False, trust_env=False) as client:
        async with client.stream("POST", c.origin + "/v1/execute", content=raw, headers=headers) as response:
            if response.status_code != 200:
                raise RuntimeError("PUL did not complete execution")
            body = bytearray()
            async for chunk in response.aiter_bytes():
                body.extend(chunk)
                if len(body) > 3 * 1024 * 1024:
                    raise RuntimeError("PUL response too large")
    result = json.loads(body)
    if not isinstance(result, dict) or result.get("status") != "completed" or not result.get("receiptId"):
        raise RuntimeError("PUL did not confirm execution")
    output = result.get("output")
    if not isinstance(output, dict) or output.get("provider") != "starling" or output.get("mode") != "provider_sandbox" or not output.get("responseSha256"):
        raise RuntimeError("PUL did not confirm provider sandbox response")
    return result
