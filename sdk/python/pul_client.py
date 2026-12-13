"""Thin local PUL v1 client. No provider or operator credentials."""
import json
import re
import urllib.request
import urllib.error
from dataclasses import dataclass
from typing import Optional

KNOWN = frozenset(("completed","approval_required","in_progress","failed","rejected","expired","cancelled","uncertain","simulated"))
APP = re.compile(r"^[A-Za-z0-9][A-Za-z0-9_-]{0,127}$")
TOKEN = re.compile(r"^pul_[a-f0-9]{64}$")
ENDPOINT = re.compile(r"^http://127[.]0[.]0[.]1:([0-9]{1,5})/?$")
RECEIPT = re.compile(r"^rec_[0-9]{1,20}$")
OP = re.compile(r"^[a-z][a-z0-9_.-]{0,127}$")
MAX = 4 << 20

class NoRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, req, fp, code, msg, headers, newurl):
        return None

@dataclass(frozen=True)
class Result:
    status: str
    raw_status: str
    receipt_id: Optional[str]
    approval_id: Optional[str]
    provider_effect: Optional[str]
    mode: Optional[str]
    http_status: int
    output: Optional[dict] = None
    error_code: Optional[str] = None
    @property
    def confirmed(self):
        return self.status == "completed" and self.provider_effect == "confirmed_success" and self.mode == "live"

def result_from(value, http_status):
    if not isinstance(value, dict):
        raise ValueError("invalid result")
    status = value.get("status", value.get("executionStatus", "unknown"))
    if not isinstance(status, str):
        status = "unknown"
    return Result(status if status in KNOWN else "unknown", status,
                  value.get("receiptId", value.get("id")), value.get("approvalId"),
                  value.get("providerEffect"), value.get("mode"), http_status,
                  value.get("output") if isinstance(value.get("output"), dict) else None,
                  value.get("errorCode") if value.get("errorCode") in (
                      "approval_connection_required","policy_denied","credential_missing",
                      "reauth_required","outcome_uncertain","execution_failed") else None)

class Client:
    def __init__(self, endpoint, app, token):
        match = ENDPOINT.fullmatch(endpoint)
        if not match or not 1 <= int(match[1]) <= 65535 or not APP.fullmatch(app) or not TOKEN.fullmatch(token):
            raise ValueError("explicit loopback endpoint and scoped app credential required")
        self.endpoint, self.app, self._token = endpoint.rstrip("/"), app, token
        self._opener = urllib.request.build_opener(urllib.request.ProxyHandler({}), NoRedirect())

    def _request(self, method, path, payload=None):
        data = json.dumps(payload, separators=(",",":"), allow_nan=False).encode() if payload is not None else None
        if data is not None and len(data) > 1 << 20:
            raise ValueError("input too large")
        req = urllib.request.Request(self.endpoint + path, data=data, method=method, headers={
            "Authorization":"Bearer " + self._token, "X-PUL-App":self.app, "Content-Type":"application/json"})
        try:
            try:
                response = self._opener.open(req, timeout=30)
            except urllib.error.HTTPError as e:
                response = e
            with response:
                status = response.code
                if 300 <= status < 400:
                    raise RuntimeError("redirect refused")
                body = response.read(MAX+1)
                if len(body) > MAX:
                    raise RuntimeError("runtime response too large")
                return status, json.loads(body)
        except (OSError, ValueError, RuntimeError) as exc:
            raise RuntimeError("runtime outcome unavailable; reconcile before retry") from None

    def execute(self, operation, connection, input, idempotency_key, mode="live"):
        if not OP.fullmatch(operation) or not isinstance(input, dict) or not idempotency_key or len(idempotency_key)>128 or mode!="live":
            raise ValueError("explicit live request and idempotency key required")
        status, value = self._request("POST","/v1/execute",{
            "operation":operation,"connection":connection,"input":input,"mode":mode,"idempotencyKey":idempotency_key})
        return result_from(value,status)

    def execution(self, receipt_id):
        if not RECEIPT.fullmatch(receipt_id):
            raise ValueError("invalid execution ID")
        status, value = self._request("GET","/v1/executions/"+receipt_id)
        if status != 200:
            raise RuntimeError("execution unavailable")
        return result_from(value,status)

    def receipt(self, receipt_id):
        if not RECEIPT.fullmatch(receipt_id):
            raise ValueError("invalid receipt ID")
        status, value = self._request("GET","/v1/receipts/"+receipt_id)
        if status != 200:
            raise RuntimeError("receipt unavailable")
        return result_from(value,status)

    def search(self, query, page_token="", limit=25):
        from urllib.parse import urlencode
        if not 1 <= limit <= 100:
            raise ValueError("invalid limit")
        status,value=self._request("GET","/v1/search?"+urlencode({"q":query,"pageToken":page_token,"limit":limit}))
        if status!=200 or not isinstance(value,dict):
            raise RuntimeError("search unavailable")
        return value

    def cancel(self, receipt_id):
        if not RECEIPT.fullmatch(receipt_id):
            raise ValueError("invalid execution ID")
        status,value=self._request("POST","/v1/executions/"+receipt_id+"/cancel",{})
        return result_from(value,status)

    def replay_recorded(self, operation, connection, input, idempotency_key):
        if not OP.fullmatch(operation) or not connection or not isinstance(input, dict) or not idempotency_key or len(idempotency_key)>128:
            raise ValueError("invalid replay")
        status,value=self._request("POST","/v1/execute",{"operation":operation,"connection":connection,"input":input,"mode":"replay","fixtureNamespace":"recorded","idempotencyKey":idempotency_key})
        return result_from(value,status)
