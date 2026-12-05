#!/bin/sh
# README "Where it stands" must match the tool. Front-end rows (marked
# `checked`) are re-derived here from a fresh -report over all three corpora;
# backend rows need -check (hours, the prover), so only their stamps are checked.
set -e
cd "$(dirname "$0")/.."
GNO=$(cd "${GNO:-${GNOROOT:-../gno}}" && pwd)
# The tree must be the pinned one before anything is measured against it.
GNOROOT="$GNO" sh scripts/check-gnoroot.sh
BIN="${TMPDIR:-/tmp}/gnoprove-readme-check"
OUT="${TMPDIR:-/tmp}/gnoprove-readme-check.out"
go build -o "$BIN" .
"$BIN" -report "$GNO/examples/gno.land/p,$GNO/examples/gno.land/r,$GNO/gnovm/stdlibs" > "$OUT" 2>&1

fail=0
bad() { echo "FAIL: $*"; fail=1; }

# The section, and the fixed-width block inside it.
awk '/^## Where it stands/{on=1;next} on&&/^## /{exit} on' docs/details.md > "$OUT.sec"
awk '/^```/{n++;next} n==1' "$OUT.sec" > "$OUT.block"
[ -s "$OUT.block" ] || { echo "FAIL: no table under \"## Where it stands\""; exit 1; }

# What the tool says, laid out exactly as the README block lays it out.
awk '
function cell(n, p) { return sprintf("%6s%-10s", n, p == "" ? "" : "  " p) }
function row(lab, k,   s, i) {
	s = sprintf("%-26s", lab)
	for (i = 1; i <= 3; i++) s = s cell(v[i, k], pc[i, k])
	return s "   checked"
}
/^=+ /                  { c++; fn = 0; next }
/^corpus:/              { print "corpus " c " " $2 > "/dev/stderr" }
/^packages:/            { v[c, "pk"] = $2 }
/no refusals at all$/   { v[c, "nr"] = $1 }
/no refusals once callback/ { v[c, "cb"] = $1 }
/^files:/               { v[c, "fi"] = $2 }
/^parsed:/              { v[c, "pa"] = $2 }
/^translated:/          { v[c, "ft"] = $2; pc[c, "ft"] = "(" substr($3, 2) ")" }
/^functions:/           { v[c, "fn"] = $2; fn = 1 }
fn && /^  translated /  { v[c, "fx"] = $2; pc[c, "fx"] = $3; fn = 0 }
END {
	if (c != 3) { print "expected 3 corpora, report has " c > "/dev/stderr"; exit 1 }
	print row("packages", "pk")
	print row("  no refusals at all", "nr")
	print row("  once callbacks bound", "cb")
	print row("files", "fi")
	print row("  parsed", "pa")
	print row("  translated", "ft")
	print row("functions", "fn")
	print row("  translated", "fx")
}' "$OUT" > "$OUT.want" 2> "$OUT.corpus"

echo "derived by -report (p/, r/, stdlibs):"
cat "$OUT.want"
grep ' checked$' "$OUT.block" > "$OUT.have" || true
if ! diff -u "$OUT.have" "$OUT.want" > "$OUT.diff"; then
	bad "front-end rows differ from -report (- README, + tool):"; cat "$OUT.diff"
fi

# The corpus commit the prose names is the one every corpus was measured at.
corpus=$(grep '^Front-end rows' "$OUT.sec" | sed -n 's/.*corpus `\([0-9a-f]*\)`.*/\1/p')
[ -n "$corpus" ] || bad "no \"Front-end rows ... corpus \`<commit>\`\" line in the prose"
while read -r _ i got; do
	echo "corpus $i at $got"
	[ "$got" = "$corpus" ] || bad "corpus $i is at $got, README says $corpus"
done < "$OUT.corpus"

# A dirty .gno under a root would pass as the clean commit; other dirt is ignored.
for root in examples/gno.land/p examples/gno.land/r gnovm/stdlibs; do
	git -C "$GNO" status --porcelain --untracked-files=all -- "$root" > "$OUT.dirty"
	if grep '\.gno$' "$OUT.dirty" > "$OUT.dgno"; then
		bad "$root has modified or untracked .gno files:"; cat "$OUT.dgno"
	fi
	n=$(grep -cv '\.gno$' "$OUT.dirty" || true)
	[ "$n" = 0 ] || { echo "ignored in $root ($n non-.gno):"; grep -v '\.gno$' "$OUT.dirty"; }
done

# Every numeric row is either re-derived or stamped; stamps agree with the prose.
stamp=$(grep '^Backend rows are stamped' "$OUT.sec" | sed -n 's/^[^`]*`\([0-9a-f]*\)`.*/\1/p')
[ -n "$stamp" ] || bad "no \"Backend rows are stamped \`<commit>\`\" line in the prose"
# Stamps are commits of the published repo (ltzmaxwell/gnoprove); a subtree
# checkout cannot resolve them, so an unresolved stamp is noted, not failed.
[ -z "$stamp" ] || git rev-parse --verify --quiet "$stamp^{commit}" > /dev/null || echo "note: prose stamp $stamp does not resolve here"
echo "backend rows stamped, not re-derived (prose stamp: $stamp):"
grep '[0-9]' "$OUT.block" | grep -v ' checked$' > "$OUT.rest" || true
while IFS= read -r line; do
	s=$(printf '%s\n' "$line" | sed -n 's/.* `\([0-9a-f]*\)`$/\1/p')
	echo "  $line"
	if [ -z "$s" ]; then bad "row neither checked nor stamped: $line"
	elif [ "$s" != "$stamp" ]; then bad "row stamp $s differs from prose stamp $stamp"
	elif ! git rev-parse --verify --quiet "$s^{commit}" > /dev/null; then echo "  note: row stamp $s does not resolve here"
	fi
done < "$OUT.rest"
for lab in 'functions well-formed' 'verifies' 'fails for want of specs' 'ill-typed' 'parse error' 'backend fault' 'internal fault'; do
	grep -q "^  $lab.* \`[0-9a-f]*\`\$" "$OUT.block" || bad "backend row \"$lab\" missing or unstamped"
done

# Every translated file lands in exactly one verdict row. The tool's own
# table once dropped internal faults, and the README inherited the gap:
# stdlibs read 107 of 109 and looked complete.
awk '
	/^  translated / && !seen { seen = 1; t[1] = $2; t[2] = $4; t[3] = $6; next }
	/^  (verifies|fails for want of specs|ill-typed|parse error|backend fault|internal fault)/ {
		for (i = 1; i <= 3; i++) { n = $(NF - 4 + i); if (n ~ /^[0-9]+$/) v[i] += n }
	}
	END {
		split("p r stdlibs", nm, " ")
		for (i = 1; i <= 3; i++)
			if (v[i] != t[i])
				printf "%s: verdict rows sum to %d, %d files translated\n", nm[i], v[i], t[i]
	}
' "$OUT.block" > "$OUT.sum"
[ -s "$OUT.sum" ] && { bad "backend rows do not account for every translated file:"; cat "$OUT.sum"; }

[ "$fail" = 0 ] && echo "README matches." || exit 1
