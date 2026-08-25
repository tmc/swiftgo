#!/bin/bash
# count-ledgers.sh — the paired reporting rule, mechanically enforced.
# b4104d4: "Neither number may be reported without the other."
# Prints BOTH ledger counts or fails. Never quote one number alone.
set -euo pipefail
cd "$(dirname "$0")/.."
PLANNER=$(jq -c '{calls:(.calls|length),lookups:(.lookups|length)}' internal/swiftuiprobe/testdata/s1/callplans.json)
OPS=$(jq 'length' internal/swiftuiprobe/testdata/v2/operations.json)
DIRECT_SITES=$(jq '[.files[].total_rt_sites] | add' internal/swiftuiprobe/testdata/v2/direct_resolution.json)
DIRECT_IDS=$(jq '[.files[].identities[]] | length' internal/swiftuiprobe/testdata/v2/direct_resolution.json)
echo "PLANNER LEDGER (callplans.json): $PLANNER ; operations census: $OPS"
echo "SECOND LEDGER (direct_resolution.json): identities=$DIRECT_IDS across $DIRECT_SITES resolution sites"
echo "RULE: report both lines together or neither."
