#!/usr/bin/env bash
# Compare the connector templates with the Connector builders of the operator.
# Usage: tests/operator/run.sh <checkout of OmniTrustILM/operator>
set -euo pipefail

operator=$(cd "$1" && pwd)
tests=$(cd "$(dirname "$0")/.." && pwd)
copy="$operator/internal/builder/connector/helm_common_$$_test.go"

trap 'rm -f "$copy"' EXIT
cp "$tests/operator/compare_test.go" "$copy"
helm dependency update "$tests/connector" > /dev/null
cd "$operator"
CASES="$tests/operator/cases" CHART="$tests/connector" \
  go test -count=1 -run TestChartMatchesOperator ./internal/builder/connector
