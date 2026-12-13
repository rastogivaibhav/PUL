"""Read-only heuristic audit of tracked Git objects. Only aggregate counts leave this process."""
import collections
import os
import re
import subprocess
import sys

def git(*args):
    return subprocess.check_output(["git", *args], stderr=subprocess.DEVNULL)

EMAIL = re.compile(rb"(?i)(?<![a-z0-9_.+-])[a-z0-9][a-z0-9_.+-]{0,63}@[a-z0-9][a-z0-9.-]{0,190}\.[a-z]{2,24}(?![a-z0-9_.-])")
PHONE = re.compile(rb"(?<![0-9a-z])(?:\+44[ .()-]*(?:7|1|2)[0-9 .()-]{8,15}|\+91[ .()-]*[6-9][0-9 .()-]{8,14}|\+1[ .()-]*[2-9][0-9 .()-]{8,15}|07[0-9]{3}[ -]?[0-9]{3}[ -]?[0-9]{3})(?![0-9a-z])", re.I)
POSTCODE = re.compile(rb"(?i)(?<![a-z0-9])[a-z]{1,2}[0-9][a-z0-9]?[ ]+[0-9][a-z]{2}(?![a-z0-9])")
NI = re.compile(rb"(?i)(?<![a-z0-9])[a-ceghj-pr-tw-z]{2}[ ]*[0-9]{2}[ ]*[0-9]{2}[ ]*[0-9]{2}[ ]*[a-d](?![a-z0-9])")
PRIVATE_KEY = re.compile(rb"-----BEGIN (?:[A-Z0-9 ]+ )?PRIVATE KEY-----")
URL_CREDENTIAL = re.compile(rb"(?i)\b(?:https?|postgres(?:ql)?|mysql|mongodb(?:\+srv)?|redis|amqp)://[^/\s:@<>\x22\x27]+:[^/\s@<>\x22\x27]+@")
TOKEN = re.compile(rb"(?i)\b(?:gh[pousr]_[a-z0-9]{30,}|github_pat_[a-z0-9_]{30,}|xox[baprs]-[a-z0-9-]{15,}|sk-(?:proj-)?[a-z0-9_-]{30,}|AKIA[A-Z0-9]{16}|AIza[0-9A-Za-z_-]{35}|pul_[0-9a-f]{64})\b")
ASSIGNMENT = re.compile(rb"""(?im)(?:["']?(?:api[_-]?key|access[_-]?token|refresh[_-]?token|client[_-]?secret|password|private[_-]?key|authorization|PUL_ADMIN_TOKEN|PUL_SECRET_KEY)["']?)\s*[:=]\s*["']([^"'\r\n]{8,256})["']""")
PII_FIELD = re.compile(rb"""(?im)["']?(?:full[_ -]?name|first[_ -]?name|last[_ -]?name|date[_ -]?of[_ -]?birth|birth[_ -]?date|home[_ -]?address|street[_ -]?address|customer[_ -]?name|employee[_ -]?id|national[_ -]?insurance[_ -]?number|passport[_ -]?number)["']?\s*[:=]\s*["']([^"'\r\n]{3,160})["']""")
SENSITIVE_PATH = re.compile(rb"(?i)(?:^|/)(?:\.env(?:$|\.)|\.netrc$|\.npmrc$|id_(?:rsa|ed25519)$|(?:credentials|secrets)[^/]*\.(?:json|ya?ml|txt)$|[^/]+\.(?:pem|key|p12|pfx|sqlite3?|db|har|log|csv|xlsx|kdbx)$)")
PLACEHOLDER = re.compile(rb"(?i)(?:example|placeholder|fixture|dummy|fake|synthetic|redacted|replace[-_ ]?me|changeme|your[-_ ]|test[-_]|sample|<[^>]+>|\$\{|\{\{)")
MAX_BLOB = 8 * 1024 * 1024

def email_kind(value):
    local, host = value.lower().rsplit(b"@", 1)
    if host in (b"users.noreply.github.com", b"noreply.github.com"):
        return "github_noreply_email"
    if host in (b"example.com", b"example.net", b"example.org") or host.endswith((b".example", b".test", b".invalid", b".localhost")):
        return "reserved_example_email"
    return "nonexample_email_candidate"

def matches(data):
    found = collections.defaultdict(set)
    for x in EMAIL.findall(data):
        found[email_kind(x)].add(x.lower())
    for name, pattern in (("phone_candidate", PHONE), ("uk_postcode_candidate", POSTCODE),
                          ("uk_ni_candidate", NI), ("private_key_marker", PRIVATE_KEY),
                          ("credential_url_candidate", URL_CREDENTIAL), ("token_pattern_candidate", TOKEN)):
        found[name].update(pattern.findall(data))
    for name, pattern in (("literal_credential_candidate", ASSIGNMENT), ("literal_pii_field_candidate", PII_FIELD)):
        found[name].update(x for x in pattern.findall(data) if not PLACEHOLDER.search(x))
    return {k: v for k, v in found.items() if v}

def audit():
    target = os.environ["PUL_AUDIT_TARGET"]
    if not re.fullmatch("[0-9a-f]{40}", target):
        raise ValueError("invalid target")
    if git("rev-parse", "--is-shallow-repository").strip() != b"false":
        raise ValueError("shallow checkout")
    refs = git("for-each-ref", "--format=%(refname)", "refs/remotes/origin", "refs/tags").decode().splitlines()
    refs = [r for r in refs if not r.endswith("/HEAD") and "/audit/public-exposure-" not in r]
    revisions = list(dict.fromkeys([target] + refs))
    tree = git("ls-tree", "-r", "-z", target)
    current = set()
    current_sensitive = 0
    for row in tree.split(b"\x00"):
        if not row:
            continue
        meta, path = row.split(b"\t", 1)
        mode, kind, oid = meta.split()
        if kind == b"blob":
            current.add(oid)
            current_sensitive += bool(SENSITIVE_PATH.search(path))
    history = {}
    for row in git("rev-list", "--objects", *revisions, "--").splitlines():
        oid, _, path = row.partition(b" ")
        history[oid] = path
    # Emit only the ordinal of a candidate in the sorted target blob paths.
    # Do not print matched values, locations, or URL authorities.
    entries = sorted(row.split(b"\t",1)[1] for row in tree.split(b"\x00") if row and row.split(b"\t",1)[0].split()[1]==b"blob")
    for index, path in enumerate(entries):
        data = git("show", target+":"+os.fsdecode(path))
        hits = URL_CREDENTIAL.findall(data)
        if hits:
            print(f"credential_url_review_ordinal={index} candidate_count={len(set(hits))}")
    # Check types/sizes in one batch; scan unique reachable blobs, not patch text.
    info = subprocess.run(["git", "cat-file", "--batch-check=%(objectname) %(objecttype) %(objectsize)"],
                          input=b"\n".join(history)+b"\n", stdout=subprocess.PIPE,
                          stderr=subprocess.DEVNULL, check=True).stdout.splitlines()
    counts = collections.Counter()
    now_counts = collections.Counter()
    unique = collections.defaultdict(set)
    blobs = 0
    binary = 0
    oversized = 0
    historical_sensitive = 0
    child = subprocess.Popen(["git", "cat-file", "--batch"], stdin=subprocess.PIPE, stdout=subprocess.PIPE, stderr=subprocess.DEVNULL)
    try:
        for row in info:
            oid, kind, size = row.split()
            if kind != b"blob":
                continue
            blobs += 1
            historical_sensitive += bool(SENSITIVE_PATH.search(history[oid]))
            if int(size) > MAX_BLOB:
                oversized += 1
                continue
            child.stdin.write(oid+b"\n")
            child.stdin.flush()
            header = child.stdout.readline().split()
            if len(header) != 3 or header[0] != oid or int(header[2]) != int(size):
                raise ValueError("object read mismatch")
            data = child.stdout.read(int(size))
            if len(data) != int(size) or child.stdout.read(1) != b"\n":
                raise ValueError("truncated object")
            if b"\x00" in data:
                binary += 1
                continue
            for category, values in matches(data).items():
                counts[category] += 1
                unique[category].update(values)
                if oid in current:
                    now_counts[category] += 1
    finally:
        child.stdin.close()
        child.stdout.close()
        if child.wait() != 0:
            raise RuntimeError("object reader failed")
    meta = git("log", "--format=%ae%n%ce", *revisions, "--")
    meta_emails = set(EMAIL.findall(meta))
    meta_counts = collections.Counter(email_kind(x) for x in meta_emails)
    print("audit_target="+target)
    print("reachable_commits="+git("rev-list", "--count", *revisions, "--").decode().strip())
    print("unique_reachable_blobs="+str(blobs))
    print("current_unique_blobs="+str(len(current)))
    print("binary_blobs_not_text_scanned="+str(binary))
    print("oversized_blobs_not_scanned="+str(oversized))
    print("current_sensitive_path_candidates="+str(current_sensitive))
    print("historical_sensitive_path_candidates="+str(historical_sensitive))
    categories = ("github_noreply_email", "reserved_example_email", "nonexample_email_candidate",
                  "phone_candidate", "uk_postcode_candidate", "uk_ni_candidate", "literal_pii_field_candidate",
                  "private_key_marker", "credential_url_candidate", "token_pattern_candidate", "literal_credential_candidate")
    for c in categories:
        print(f"{c}: current_blobs={now_counts[c]} historical_blobs={counts[c]} distinct_candidates={len(unique[c])}")
    for c in ("github_noreply_email", "reserved_example_email", "nonexample_email_candidate"):
        print(f"commit_author_or_committer_{c}={meta_counts[c]}")
    print("Heuristic counts only; candidates require private triage. No match values, paths or author identities emitted.")

if __name__ == "__main__":
    try:
        audit()
    except Exception:
        print("Privacy audit did not complete; no clean result claimed.", file=sys.stderr)
        sys.exit(1)
