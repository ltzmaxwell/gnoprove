#!/bin/sh
# The gno tree the tool resolves against must sit at GNO_COMMIT, and go.mod's
# github.com/gnolang/gno must be that commit or an ancestor of it.
# Tree: $GNOROOT, else walk up from the cwd (as types.go gnoRoot does), else go.work.
set -e
start=$(pwd)
cd "$(dirname "$0")/.."
pin=$(tr -d ' \n' < GNO_COMMIT)
[ ${#pin} -ge 40 ] || { echo "FAIL: GNO_COMMIT is not a full sha: $pin"; exit 1; }

tree=${GNOROOT:-}
from=GNOROOT
if [ -z "$tree" ]; then
	dir=$start
	while :; do
		for c in "$dir" "$dir/gno"; do
			[ -d "$c/gnovm/stdlibs" ] && { tree=$c; from="walk up from $start"; break 2; }
		done
		[ "$dir" = / ] && break
		dir=$(dirname "$dir")
	done
fi
if [ -z "$tree" ] && [ -f go.work ]; then
	rel=$(sed -n 's|^replace github.com/gnolang/gno => *\([^ ]*\).*|\1|p' go.work)
	[ -n "$rel" ] && { tree=$rel; from=go.work; }
fi
[ -n "$tree" ] || { echo "FAIL: no gno tree (set GNOROOT)"; exit 1; }
tree=$(cd "$tree" && pwd) || { echo "FAIL: gno tree $tree ($from) does not exist"; exit 1; }

head=$(git -C "$tree" rev-parse HEAD 2>/dev/null) || { echo "FAIL: $tree ($from) is not a git checkout"; exit 1; }
case "$head" in
"$pin"*) ;;
*) echo "FAIL: gno tree $tree ($from) is at $head, GNO_COMMIT is $pin"; exit 1 ;;
esac

modver=$(sed -n 's|^require github.com/gnolang/gno \(v[^ ]*\).*|\1|p' go.mod)
modsha=${modver##*-}
[ -n "$modsha" ] || { echo "FAIL: no github.com/gnolang/gno pseudo-version in go.mod"; exit 1; }
git -C "$tree" rev-parse --verify --quiet "$modsha^{commit}" > /dev/null ||
	{ echo "FAIL: go.mod's gno commit $modsha ($modver) is not in $tree"; exit 1; }
git -C "$tree" merge-base --is-ancestor "$modsha" "$pin" ||
	{ echo "FAIL: go.mod's gno commit $modsha ($modver) is not an ancestor of GNO_COMMIT $pin"; exit 1; }

echo "GNO_COMMIT $pin: gno tree $tree ($from)"
echo "go.mod gno $modver: ancestor of GNO_COMMIT"
