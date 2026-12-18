#!/usr/bin/env bash
# Run the opt-in real Pi smoke test with the default Worker/Analyst profiles.
set -euo pipefail
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
export PATH="/usr/local/go/bin:$PATH"
cd "$ROOT"
BUGFLOW_REAL_PI_SMOKE=1 go test ./internal/agent -run TestRealPiSmoke -v
