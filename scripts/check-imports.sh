#!/usr/bin/env bash
# Enforces the one import rule the architecture depends on: internal/api is the
# top layer, so only cmd/* (and other api packages) may import it. Services,
# domain, data, platform and tooling must go through services instead.
set -euo pipefail
cd "$(dirname "$0")/.."

violations=$(go list -f '{{.ImportPath}}|{{join .Imports " "}}' ./... | while IFS='|' read -r pkg imports; do
	case "$pkg" in
		bizMate/cmd/* | bizMate/internal/api/*) continue ;;
	esac
	for imp in $imports; do
		case "$imp" in
			bizMate/internal/api/*) echo "$pkg -> $imp" ;;
		esac
	done
done)

if [ -n "$violations" ]; then
	echo "import boundary violated (internal/api is the top layer; only cmd/* may import it):" >&2
	echo "$violations" >&2
	exit 1
fi
echo "import boundaries ok"
