"""Conservative smoke-regression guard, not a production latency SLO."""
import json
import math
import statistics
import sys
from collections import defaultdict

# Non-race Linux CI baseline: commit 3e90882bda12124db8e1ac248200eedfb5e9928e.
# Worst of 3 measured p95/p99 x ~3, min throughput x ~0.3, max alloc x ~2.5.
# Signed-transition baseline measured separately on the preceding verified commit.
LIMITS = {
    "sqlite_contended_two_apps": (64, 150, 225, 60, 8500000),
    # Measured signed-transition baseline: 9e0975c, run 49085838496.
    "sqlite_signed_transitions_two_apps": (64, 115, 170, 65, 14500000),
    "signed_export_and_verify_32_receipts": (16, 16, 16, 65, 38000000),
    "remote_mcp_2025-11-25": (24, 65, 65, 60, 23000000),
    "remote_mcp_2026-07-28": (24, 55, 60, 60, 27000000),
}
EXPECTED = {name: row[0] for name, row in LIMITS.items()}
EXPECTED["sqlite_signed_transitions_two_apps"] = 64
rows = defaultdict(list)
with open(sys.argv[1], encoding="utf-8") as log:
    for line in log:
        if not line.startswith("F19_PERF "):
            continue
        row = json.loads(line[len("F19_PERF "):])
        name = row["workload"]
        if name not in EXPECTED or row["samples"] != EXPECTED[name]:
            raise SystemExit("unexpected performance workload")
        for key in ("p50Ms", "p95Ms", "p99Ms", "opsPerSecond", "allocatedBytes", "heapEndBytes"):
            value = row[key]
            if not isinstance(value, (int, float)) or not math.isfinite(value) or value <= 0:
                raise SystemExit("invalid performance sample")
        if not row["p50Ms"] <= row["p95Ms"] <= row["p99Ms"]:
            raise SystemExit("invalid percentile ordering")
        rows[name].append(row)
for name, count in EXPECTED.items():
    if len(rows[name]) != 3:
        raise SystemExit("missing repeated workload: " + name)
    med = {key: statistics.median(row[key] for row in rows[name]) for key in
           ("p50Ms", "p95Ms", "p99Ms", "opsPerSecond", "allocatedBytes", "heapEndBytes")}
    print(name, json.dumps(med, sort_keys=True))
    if name in LIMITS:
        _, p95, p99, throughput, allocations = LIMITS[name]
        if med["p95Ms"] > p95 or med["p99Ms"] > p99 or med["opsPerSecond"] < throughput or med["allocatedBytes"] > allocations:
            raise SystemExit("controlled performance regression: " + name)
print("F19 measured baseline smoke thresholds passed")
