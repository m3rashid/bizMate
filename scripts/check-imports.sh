#!/usr/bin/env bash
# Enforces the intended import direction across the backend layers:
#   api (top) -> services -> domain -> platform, with data implementing the repositories
#   api and domain use. internal/api is the top layer, so only cmd/* and api packages
#   may import it.
# Known inversions are listed explicitly as debt: any NEW kind of edge fails.
set -euo pipefail
cd "$(dirname "$0")/.."

layer_of() {
	case "$1" in
		bizMate/internal/platform/*) echo platform ;;
		bizMate/internal/data/*) echo data ;;
		bizMate/internal/domain/*) echo domain ;;
		bizMate/internal/services/*) echo services ;;
		bizMate/internal/api/*) echo api ;;
	esac
}

violations=""
while IFS='|' read -r pkg imports; do
	case "$pkg" in
		bizMate/cmd/*) continue ;;
	esac
	from="$(layer_of "$pkg")"
	for imp in $imports; do
		# internal/api is the top layer: only cmd/* and api packages may import it.
		case "$imp" in
			bizMate/internal/api/*)
				case "$pkg" in
					bizMate/internal/api/*) ;;
					*) violations+="$pkg -> $imp (only cmd/* and api/* may import api)"$'\n' ;;
				esac
				continue ;;
		esac
		[ -n "$from" ] || continue
		to="$(layer_of "$imp")"
		[ -n "$to" ] || continue

		case "$from:$to" in
			# same layer, or a downward edge
			platform:platform | data:data | data:platform | domain:domain | domain:platform | \
				services:services | services:platform | services:data | services:domain | api:*)
				;;
			# data may depend on the shared domain kernel only
			data:domain)
				case "$imp" in
					bizMate/internal/domain/model | bizMate/internal/domain/model/*) ;;
					*) violations+="$pkg -> $imp (data may only import domain/model)"$'\n' ;;
				esac
				;;
			# known inversions kept as debt: fix one, then delete its line
			platform:data | domain:data | domain:services)
				;;
			*)
				violations+="$pkg -> $imp ($from may not import $to)"$'\n'
				;;
		esac
	done
done < <(go list -f '{{.ImportPath}}|{{join .Imports " "}}' ./...)

if [ -n "$violations" ]; then
	echo "import boundary violated:" >&2
	echo "$violations" >&2
	exit 1
fi
echo "import boundaries ok"
