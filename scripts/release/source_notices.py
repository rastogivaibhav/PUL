"""Verbatim source-level attribution excerpts for the pinned Go toolchain."""
import hashlib
import json
import re

COMMENT = re.compile(rb"(?m)^(?:[ \t]*//[^\n]*(?:\n|$))+")
SPECIAL = {
    "src/crypto/internal/fips140/aes/aes_generic.go": (b"This code is hereby placed in the public domain.",),
    "src/crypto/internal/fips140/edwards25519/scalar.go": (b"The fiat-crypto Authors",),
    "src/math/exp_amd64.s": (b"The software is in public domain.",),
    "src/runtime/memmove_amd64.s": (b"Lucent Technologies",),
}

def go_notices(source, base, version):
    lock = json.loads((source/"scripts/release/go-source-notices.json").read_bytes())
    if version != lock["toolchain"] or len(lock["files"]) != 24:
        raise ValueError("unreviewed Go source notice set")
    for name, pin in sorted(lock["files"].items()):
        p = base/name
        if not p.resolve().is_relative_to(base.resolve()) or p.is_symlink():
            raise ValueError("invalid Go notice source")
        raw = p.read_bytes()
        if hashlib.sha256(raw).hexdigest() != pin:
            raise ValueError("Go source notice input changed: "+name)
        groups = [m.group() for m in COMMENT.finditer(raw)]
        if name in SPECIAL:
            matches = [g for g in groups if all(k in g for k in SPECIAL[name])]
            if len(matches) != 1:
                raise ValueError("ambiguous source notice: "+name)
            notice = matches[0]
        else:
            matches = []
            for group in groups:
                for pattern in (
                    rb"(?m)^// Copyright \(C\) \d+ by Sun Microsystems[^\n]*\n(?:^//[^\n]*\n)*?^// is preserved\.[^\n]*\n",
                    rb"(?m)^// Cephes Math Library Release[^\n]*\n(?:^//[^\n]*\n)*?^// guarantee\.[^\n]*\n",
                ):
                    matches.extend(re.findall(pattern, group))
            if len(matches) != 1:
                raise ValueError("ambiguous source notice: "+name)
            notice = matches[0]
        yield "PUL-source-notices/"+name+".txt", notice
