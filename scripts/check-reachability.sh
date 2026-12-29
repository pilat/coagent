#!/bin/sh

set -eu

# Byte order: comm needs both lists sorted the same way on every host.
LC_ALL=C
export LC_ALL

module=github.com/pilat/coagent
binaries="./cmd/coagent ./cmd/releasebuilder ./cmd/pathcalls"
parked=scripts/parked

command -v deadcode >/dev/null 2>&1 || { echo "deadcode missing; run make tools"; exit 1; }
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
trap 'exit 1' HUP INT TERM

# deadcode never sees a package that no binary imports, so those are compared by name.
GOOS=linux go list -f '{{if or .GoFiles .CgoFiles}}{{.ImportPath}}{{end}}' ./... > "$work/list"
awk -v prefix="$module/" 'index($0, prefix) == 1 {
	path = substr($0, length(prefix) + 1)
	if (path !~ /^ai\// && path !~ /test$/) print path
}' "$work/list" > "$work/packages"
sort -o "$work/packages" "$work/packages"
# shellcheck disable=SC2086
GOOS=linux go list -deps $binaries > "$work/deps"
awk -v prefix="$module/" 'index($0, prefix) == 1 { print substr($0, length(prefix) + 1) }' \
	"$work/deps" > "$work/linked"
sort -o "$work/linked" "$work/linked"
comm -23 "$work/packages" "$work/linked" > "$work/unlinked"
awk '!/^#/ && !/\.go$/ && NF' "$parked" > "$work/parked"
sort -o "$work/parked" "$work/parked"

failed=0
if ! diff "$work/parked" "$work/unlinked" > "$work/diff"; then
	sed -n -e "s|^> \(.*\)|\1: no binary links it and $parked does not name it|p" \
		-e "s|^< \(.*\)|\1: named in $parked but linked or gone|p" "$work/diff"
	echo "Link the package, delete it or fix $parked; parking needs the owner's word (docs/adr/0139-the-telegram-manager-is-parked.md)."
	failed=1
fi

echo "deadcode $binaries"
# shellcheck disable=SC2086
GOOS=linux deadcode $binaries > "$work/dead"
awk -F: -v parked="$parked" '
	FILENAME == parked {
		if ($0 ~ /^[^#].*\.go$/) files[$0] = 1
		next
	}
	$1 in files { seen[$1] = 1; next }
	{ print }
	END {
		for (file in files) if (!(file in seen)) print file ": named in " parked " but reachable or gone"
	}
' "$parked" "$work/dead" > "$work/findings"

if [ -s "$work/findings" ]; then
	cat "$work/findings"
	echo "Delete unreachable code or move test-only helpers into _test.go (see docs/testing.md)."
	failed=1
fi

exit "$failed"
