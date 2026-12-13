"""Offline signing. The verifier supplies independently authenticated expectations."""
import argparse
import base64
import zipfile
import getpass
import hashlib
import json
import os
from pathlib import Path
from cryptography.hazmat.primitives import serialization as ser
from cryptography.hazmat.primitives.asymmetric.ed25519 import Ed25519PrivateKey, Ed25519PublicKey
from cryptography.exceptions import InvalidSignature


def generate(path, password):
    key = Ed25519PrivateKey.generate()
    data = key.private_bytes(ser.Encoding.PEM, ser.PrivateFormat.PKCS8,
                             ser.BestAvailableEncryption(password))
    with os.fdopen(os.open(path, os.O_WRONLY | os.O_CREAT | os.O_EXCL, 0o600), "wb") as f:
        f.write(data)
    return key


def raw(public):
    return public.public_bytes(ser.Encoding.Raw, ser.PublicFormat.Raw)


def fingerprint(public):
    return hashlib.sha256(raw(public)).hexdigest()


def digest(path):
    h = hashlib.sha256()
    with path.open("rb") as f:
        for chunk in iter(lambda: f.read(1048576), b""):
            h.update(chunk)
    return h.hexdigest()


def record(path, expected):
    if set(expected) != {"commit","workflow","target","version","sequence","sbom"}:
        raise ValueError("missing release identity")
    if type(expected["sequence"]) is not int or expected["sequence"] < 1:
        raise ValueError("invalid release sequence")
    if any(type(v) is not str or not v for k,v in expected.items() if k != "sequence"):
        raise ValueError("invalid identity")
    return dict(identity=expected, sha256=digest(path), name=path.name)


def canonical(value):
    return b"pul-offline-v1\x00" + json.dumps(value, sort_keys=True, separators=(",",":")).encode()


def sign(key, path, expected):
    body = record(path, expected)
    return dict(record=body, public=raw(key.public_key()).hex(),
                fingerprint=fingerprint(key.public_key()), signature=key.sign(canonical(body)).hex())


def verify(path, proof, expected, pin, revoked):
    key = Ed25519PublicKey.from_public_bytes(bytes.fromhex(proof["public"]))
    body = record(path, expected)
    if (not isinstance(revoked, list) or pin in revoked or fingerprint(key) != pin
            or proof["fingerprint"] != pin or canonical(body) != canonical(proof["record"])):
        raise ValueError("release trust mismatch")
    try:
        key.verify(bytes.fromhex(proof["signature"]), canonical(body))
    except InvalidSignature:
        raise ValueError("bad release signature") from None


def zip_sign(key, path, version, commit, target, output):
    data = path.read_bytes()
    metadata = dict(version=version,commit=commit,target=target)
    with zipfile.ZipFile(path) as z:
        if json.loads(z.read("release.json")) != metadata:
            raise ValueError("unexpected ZIP metadata")
    manifest = dict(schema=1,metadata=metadata,size=len(data),
                    sha256="sha256:"+hashlib.sha256(data).hexdigest(),
                    keyId="sha256:"+fingerprint(key.public_key()))
    payload = b"pul-release-archive-v1\x00"+json.dumps(manifest,separators=(",",":")).encode()
    proof, public = output/(path.name+".sig.json"), output/(path.name+".pub")
    with public.open("xb") as f:
        f.write(base64.b64encode(raw(key.public_key())).rstrip(b"="))
    with proof.open("x") as f:
        json.dump(dict(manifest=manifest,signature=base64.b64encode(key.sign(payload)).decode().rstrip("=")),f)
    return proof, public


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("operation", choices=["generate","sign","verify"])
    parser.add_argument("control", type=Path, help="encrypted key or trusted policy")
    parser.add_argument("artifact", type=Path, nargs="?")
    parser.add_argument("identity", type=Path, nargs="?")
    args = parser.parse_args()
    if args.operation == "generate":
        password = getpass.getpass("New passphrase: ")
        if len(password) < 20 or password != getpass.getpass("Repeat: "):
            raise SystemExit("use a matching passphrase of at least 20 characters")
        print(fingerprint(generate(args.control, password.encode()).public_key()))
    else:
        expected = json.loads(args.identity.read_text())
        envelope = args.artifact.with_name(args.artifact.name + ".offline.json")
        if args.operation == "sign":
            key = ser.load_pem_private_key(args.control.read_bytes(), getpass.getpass().encode())
            signed = sign(key, args.artifact, expected)
            if args.artifact.suffix == ".zip":
                zip_sign(key,args.artifact,expected["version"],expected["commit"],
                         expected["target"],args.artifact.parent)
            with envelope.open("x") as f:
                json.dump(signed, f, sort_keys=True)
        else:
            policy = json.loads(args.control.read_text())
            verify(args.artifact, json.loads(envelope.read_text()), expected,
                   policy["pin"], policy["revoked"])
            print("Verified", digest(args.artifact))
