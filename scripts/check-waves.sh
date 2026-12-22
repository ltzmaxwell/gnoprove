#!/bin/sh
# Re-prove the 70 upstream packages of examples/wave1..7 and compare every
# verdict with its committed REPORT.md. -update rewrites the reports instead.
# Usage: GNOROOT=/path/to/gno sh scripts/check-waves.sh [-update] [wave...]
set -eu
cd "$(dirname "$0")/.."
GNOROOT=$(cd "${GNOROOT:-../gno}" && pwd); export GNOROOT
update=0
if [ "${1:-}" = -update ]; then update=1; shift; fi
[ $# -gt 0 ] || set -- 1 2 3 4 5 6 7
tmp=$(mktemp -d "${TMPDIR:-/tmp}/check-waves.XXXXXX")
trap 'rm -rf "$tmp"' EXIT
BIN=${GNOPROVE:-$tmp/gnoprove}
[ -n "${GNOPROVE:-}" ] || go build -o "$BIN" .

verdicts() { sed -n 's/^| `\([^`]*\)` | [^`]*`\([^`]*\)`.*/\1 \2/p' "$1" | sort; }
fail=0
for w in "$@"; do
	d=examples/wave$w
	"$BIN" -config "$d/gnoprove.toml" -report-md "$tmp/$w.md" > "$tmp/$w.log" 2>&1 || true
	[ ! -s "$tmp/$w.md" ] || sed "/<details>/,/<.details>/d; s|$GNOROOT/||g; s|$PWD/||g" "$tmp/$w.md" > "$tmp/$w.rel"
	verdicts "$tmp/$w.rel" > "$tmp/$w.got" 2>/dev/null || true
	want=$(grep -c '^name = ' "$d/gnoprove.toml")
	if [ "$(wc -l < "$tmp/$w.got" | tr -d ' ')" != "$want" ]; then
		echo "FAIL: wave $w reported $(wc -l < "$tmp/$w.got" | tr -d ' ') of $want targets" >&2
		tail -5 "$tmp/$w.log" >&2
		fail=1
		continue
	fi
	if [ "$update" = 1 ]; then
		cp "$tmp/$w.rel" "$d/REPORT.md"
	else
		verdicts "$d/REPORT.md" > "$tmp/$w.want"
		diff "$tmp/$w.want" "$tmp/$w.got" || { echo "FAIL: wave $w verdicts moved (< committed, > now)" >&2; fail=1; }
	fi
	echo "wave $w: $(grep -c '^| `[^`]*` | ✅ ' "$tmp/$w.rel" || true) of $want pass"
done
[ "$update" = 0 ] || python3 scripts/wave_status.py
exit $fail
