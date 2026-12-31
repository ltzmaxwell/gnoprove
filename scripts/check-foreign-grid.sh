#!/bin/sh
# Every way foreign-gen writes another realm's object panics on the VM, so each
# must be refused or carry a check. No prover: the checks are looked for in the
# translation. With GNOBIN set, the VM runs every case first.
# usage: check-foreign-grid.sh [depth]   env: GNOPROVE_BIN, GNOBIN, GRID_OUT
set -eu
cd "$(dirname "$0")/.."
TMP=${GRID_OUT:-$(mktemp -d "${TMPDIR:-/tmp}/foreign-grid.XXXXXX")}
[ -n "${GRID_OUT:-}" ] || trap 'rm -rf "$TMP"' EXIT
mkdir -p "$TMP"
BIN=${GNOPROVE_BIN:-$TMP/gnoprove}
[ -n "${GNOPROVE_BIN:-}" ] || go build -o "$BIN" .
go build -o "$TMP/gen" ./foreign-gen

# one.sh BIN DIR: what becomes of the one case in DIR. Where oth writes, a check
# that x is ours says nothing.
cat >"$TMP/one.sh" <<'X'
b=$1; d=$2; r=none
n=$(sed -n 's/^func \(F_[A-Za-z0-9_]*\).*/\1/p' "$d/realms/witness.gno" | head -1)
if "$b" -realms "$d/realms" -o "$d/out" >"$d/log" 2>&1; then
	case $n in *_theirs* | *_holder* | *_promoted*) want='write check.*[?] rlm\(|[?] rlm\(.*write check|== [2-9].*write check' ;; *) want='write check' ;; esac
	grep -qE "$want" "$d/out/witness.vpr" && r=checked
elif grep -q '^[^ ]*witness\.gno:[0-9][0-9]*: ' "$d/log"; then r=refused
else r=broken; fi
echo "$r $n"
[ "$r" = refused ] || [ "$r" = checked ] || { echo "== $n"; tail -20 "$d/log"; } >&2
rm -rf "$d"
X

"$TMP/gen" -depth "${1:-2}" -out "$TMP/all" >"$TMP/n"
vm=
if [ -x "${GNOBIN:-}" ]; then # each batch is one ledger row of a tree of its own
	cat >"$TMP/vm.sh" <<'X'
b=$1; n=$(basename "$b"); t=$b/vm
mkdir -p "$t/fp/$n"; cp -R scripts go.mod "$t/"; cp -R "$b/realms" "$b/vm_test.gno" "$t/fp/$n/"
echo "$n FP-1 closed FAILS fp/$n/vm_test.gno realms:realms x" >"$t/fp/LIST"
cd "$t"; sh scripts/fp-count.sh -vm >"$b/vm.log" 2>&1 || { echo "check-foreign-grid: $n does not panic as it should on the VM:"; tail -20 "$b/vm.log"; exit 1; }
X
	export GNOBIN
	ls -d "$TMP"/all/b* | xargs -P "${GRID_JOBS:-6}" -I{} sh "$TMP/vm.sh" {} >&2
	vm="; all panic on the VM"
fi
# Alone in its package, so that nothing another case does stands in for its check.
"$TMP/gen" -depth "${1:-2}" -batch 1 -out "$TMP/one" >/dev/null
find "$TMP/one" -name 'b*' -type d -prune | xargs -P "${GRID_JOBS:-6}" -I{} sh "$TMP/one.sh" "$BIN" {} | sort >"$TMP/checks"
sed -n 's/^refused //p' "$TMP/checks" >"$TMP/skip"
count() { grep -c "^$1 " "$TMP/checks" || true; }
sed -n 's/^none /no check: /p;s/^broken /no translation: /p' "$TMP/checks" | head -40
none=$(($(count none) + $(count broken)))
echo "foreign grid: $(cat "$TMP/n"); refused $(count refused), checked $(count checked), neither $none$vm"
[ "$none" = 0 ] && [ -s "$TMP/checks" ]
