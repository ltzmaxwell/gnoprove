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

# translate DIR: every batch of DIR, its log beside it
cat >"$TMP/one.sh" <<'X'
b=$1; d=$2
rc=0; "$b" -realms "$d/realms" -o "$d/out" >"$d/log" 2>&1 || rc=$?
echo "$rc" >"$d/rc"
X
translate() { ls -d "$1"/b* | xargs -P "${GRID_JOBS:-6}" -I{} sh "$TMP/one.sh" "$BIN" {}; }

# refused DIR: the cases a refusal names, by the line it stands on
refused() {
	for d in "$1"/b*; do
		sed -n 's,^[^ ]*witness\.gno:\([0-9][0-9]*\): .*,\1,p' "$d/log" | sort -nu >"$d/lines"
		awk 'NR == FNR { bad[$1] = 1; next } /^func F_/ { n = $2; sub(/\(.*/, "", n) } /^\/\/ @ invariant g_F/ { n = substr($4, 3) } /^}/ { n = "" } bad[FNR] { print (n != "" ? n : "OUTSIDE:" FNR) }' "$d/lines" "$d/realms/witness.gno"
	done | sort -u
}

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
translate "$TMP/all"
refused "$TMP/all" >"$TMP/skip"
bad=1
for pass in 1 2 3 4 5 6 7 8; do # a refusal may show only once another is gone
	rm -rf "$TMP/rest"
	"$TMP/gen" -depth "${1:-2}" -skip "$TMP/skip" -out "$TMP/rest" >"$TMP/n2"
	translate "$TMP/rest"
	refused "$TMP/rest" >"$TMP/again"
	[ -s "$TMP/again" ] || { bad=0; break; }
	sort -u "$TMP/skip" "$TMP/again" -o "$TMP/skip"
done
if [ "$bad" = 1 ] || grep -q OUTSIDE "$TMP/skip" || grep -L '^0$' "$TMP"/rest/b*/rc | grep -q .; then
	echo "check-foreign-grid: some batches have no translation:" >&2
	grep OUTSIDE "$TMP/skip" >&2 || true
	grep -L '^0$' "$TMP"/rest/b*/rc >&2 || true
	bad=1
fi
cat "$TMP"/rest/b*/out/witness.vpr | awk '
	/^method F_/ { m = $2; sub(/\(.*/, "", m); seen[m] = 0 }
	/write check/ { if (m != "") seen[m] = 1 }
	/^}/ { m = "" }
	END { for (k in seen) print seen[k], k }' | sort >"$TMP/checks"
none=$(grep -c '^0 ' "$TMP/checks" || true)
sed -n 's/^0 /no check: /p' "$TMP/checks" | head -40
echo "foreign grid: $(cat "$TMP/n"); refused $(wc -l <"$TMP/skip" | tr -d ' '), checked $(grep -c '^1 ' "$TMP/checks" || true), neither $none$vm"
[ "$bad" = 0 ] && [ "$none" = 0 ]
