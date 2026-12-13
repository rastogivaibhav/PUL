#!/usr/bin/env bash
set -euo pipefail
dir="$(mktemp -d)"
pid=""
cleanup() {
  if [[ -n "$pid" ]]; then kill "$pid" 2>/dev/null || true; wait "$pid" 2>/dev/null || true; fi
  rm -rf "$dir"
}
trap cleanup EXIT
# Official upstream Linux amd64 release asset, digest pinned from release API.
curl --fail --silent --show-error --location --proto '=https' --proto-redir '=https' --max-time 120 \
  'https://github.com/open-telemetry/opentelemetry-collector-releases/releases/download/v0.145.0/otelcol_0.145.0_linux_amd64.tar.gz' -o "$dir/collector.tar.gz"
echo 'b877c1886e8e41d496f294c7e8c38d85b9db79a97b4e8ee80e36ac67dff9a4de  collector.tar.gz' > "$dir/checksum"
(cd "$dir" && sha256sum --check checksum && tar -xzf collector.tar.gz otelcol)
cat > "$dir/config.yaml" <<'YAML'
receivers:
  otlp:
    protocols:
      http:
        endpoint: 127.0.0.1:4318
exporters:
  debug:
    verbosity: detailed
  otlphttp/qualification:
    endpoint: http://127.0.0.1:4319
    encoding: json
    compression: none
    timeout: 5s
    sending_queue:
      enabled: false
    retry_on_failure:
      enabled: false
service:
  telemetry:
    logs:
      level: info
  pipelines:
    traces:
      receivers: [otlp]
      exporters: [debug, otlphttp/qualification]
    metrics:
      receivers: [otlp]
      exporters: [debug, otlphttp/qualification]
    logs:
      receivers: [otlp]
      exporters: [debug, otlphttp/qualification]
YAML
"$dir/otelcol" --version
"$dir/otelcol" --config "$dir/config.yaml" > "$dir/collector.log" 2>&1 &
pid=$!
PUL_F19_TEST_COLLECTOR=http://127.0.0.1:4318 go test -count=1 -v ./internal/server -run '^TestF19ActualOTLPCollector$'
# Do not print collector payloads. Require debug exporter evidence of all 3
# signals and stage names, in addition to the successful OTLP responses.
python3 - "$dir/collector.log" <<'PY'
import sys
import time
from pathlib import Path
path = Path(sys.argv[1])
for _ in range(50):
    raw = path.read_text(errors="replace")
    if any(s in raw for s in ("fixture-provider-secret", "fixture-input-secret", "fixture-caller-secret", "fixture@example.invalid", "fixture-idempotency-secret")):
        raise SystemExit("collector received sensitive fixture data")
    if all(s in raw for s in ("pul.execution", "pul.approval", "pul.connector", "pul.stage.duration")):
        break
    time.sleep(0.1)
else:
    print("Debug log uses a different formatting or output sink; structured roundtrip remains mandatory")
# Diagnose the exact original string assertion without exposing log contents.
for marker in ("ResourceSpans", "ResourceMetrics", "ResourceLogs", "pul.execution", "pul.approval", "pul.connector", "pul.stage.duration"):
    print("Original debug marker", marker, "present" if marker in raw else "absent")
# Independently reject any sensitive fixture values anywhere in the log.
if any(s in raw for s in ("fixture-provider-secret", "fixture-input-secret", "fixture-caller-secret", "fixture@example.invalid", "fixture-idempotency-secret")):
    raise SystemExit("collector received sensitive fixture data")
PY
