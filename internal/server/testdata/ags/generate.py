"""Exercise the exact AGS grant signer snapshot against Go PUL."""
import json
import sys
from cryptography.hazmat.primitives import serialization
from cryptography.hazmat.primitives.asymmetric.ed25519 import Ed25519PrivateKey
from pul_dispatch import Config, prepare, grant, b64

key=Ed25519PrivateKey.generate()
config=Config("https://pul.example","fixture","tenant","bank-app","bank-agent","caller",key)
payload=prepare(config,"banking.starling.accounts",{})
raw,signed=grant(config,payload,{"id":"ags-python-decision","agent_id":"bank-agent","verdict":"PERMIT"})
print(json.dumps({"public":b64(key.public_key().public_bytes(serialization.Encoding.Raw,serialization.PublicFormat.Raw)), "body":b64(raw),"grant":signed}))
