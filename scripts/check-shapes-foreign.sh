#!/bin/sh
# The depth-3 type-shape sweep with the setter in a FOREIGN package (T257): T,
# the field types and the setter are imported, so the call is a contract-less
# foreign call. Same classes as check-shapes.sh; the last line is
# `shapes: <n> refuse <r> frame <f> noperm <p> bugs <b>`.
set -eu
cd "$(dirname "$0")/.."
GNO=$(cd "${GNO:-${GNOROOT:-../gno}}" && pwd)
export GNOROOT="$GNO"
export GNOPROVE_TIMEOUT="${GNOPROVE_TIMEOUT:-5m}"
sh scripts/check-gnoroot.sh > /dev/null
BIN=${GNOBIN:-/tmp/gnoprove-gno}
[ -x "$BIN" ] || go build -C "$GNO" -o "$BIN" ./gnovm/cmd/gno
TMP=$(mktemp -d)
held=0
release() { if [ "$held" = 1 ]; then touch /tmp/prover-free; held=0; fi; }
trap 'release; rm -rf "$TMP"' EXIT
trap 'release; exit 130' INT TERM
# Wait at most 10 minutes for the prover marker (run.sh's acquire).
acquire() {
	waited=0
	until [ -e /tmp/prover-free ] &&
		[ "$(docker ps --filter name=gnoprove- --format '{{.Names}}' | grep -v '^gnoprove-warm-' | grep -c . || true)" = 0 ]; do
		[ "$waited" -lt 600 ] || { echo "check-shapes-foreign: BLOCKED prover busy" >&2; exit 1; }
		sleep 5
		waited=$((waited + 5))
	done
	rm -f /tmp/prover-free
	held=1
}
go build -o "$TMP/gnoprove" .
go run ./shape-gen -foreign -out "$TMP/s" > /dev/null
# The VM resolves a user import only from $GNOROOT/examples; give it a root
# holding the pinned stdlibs and the generated package tree under examples.
mkdir -p "$TMP/vmroot/gnovm"
ln -s "$GNO/gnovm/stdlibs" "$TMP/vmroot/gnovm/stdlibs"
total=$(ls "$TMP/s" | wc -l | tr -d ' ')
: > "$TMP/SHAPES-FOREIGN"
: > "$TMP/prove"
row() { echo "$*" >> "$TMP/SHAPES-FOREIGN"; }
for d in "$TMP"/s/*/; do
	n=$(basename "$d")
	ln -sfn "$d/p" "$TMP/vmroot/examples"
	vm=$(cd "$d/vm" && perl -e 'alarm 60; exec @ARGV' "$BIN" run -root-dir "$TMP/vmroot" main.gno 2>&1 | tail -1) || true
	case "$vm" in '' | *[!0-9]*) row "$n bug vm=? gno run: $vm"; continue ;; esac
	[ "$vm" != 0 ] || { row "$n bug vm=0 the VM agrees with the false claim"; continue; }
	echo "$vm" > "$d/vm.out"
	if out=$("$TMP/gnoprove" -o "$d/w.vpr" "$d/w.gno" 2>&1); then
		echo "$n" >> "$TMP/prove"
	elif printf '%s\n' "$out" | grep -E 'w\.gno:[0-9]+: ' | grep -qE 'unsupported|the model cannot bound'; then
		row "$n refuse vm=$vm $(printf '%s\n' "$out" | grep -E 'w\.gno:[0-9]+: ' | head -1 | sed 's|^.*w\.gno:[0-9]*: ||')"
	else
		row "$n bug vm=$vm translation failed: $(printf '%s\n' "$out" | sed 's|^.*w\.gno:[0-9]*: ||' | head -3 | tr '\n' ' ')"
	fi
done

# The shapes that translate are proved PER at a time, each lib under a name of
# its own. Every claim is false, so each must be reported as not holding.
PER=${SHAPES_PER:-14}
split -l "$PER" "$TMP/prove" "$TMP/batch."
for b in "$TMP"/batch.*; do
	[ -s "$b" ] || continue
	d=$b.d
	mkdir -p "$d"
	{
		printf 'package shape\n\nimport (\n'
		while read -r n; do printf '\t"gno.land/p/t257/%s"\n' "$(echo "$n" | tr -d _)l"; done < "$b"
		printf ')\n'
	} > "$d/w.gno"
	while read -r n; do
		q=$(echo "$n" | tr -d _)l
		mkdir -p "$d/p/gno.land/p/t257/$q"
		sed "s/^package lib\$/package $q/" "$TMP/s/$n/p/gno.land/p/t257/lib/lib.gno" > "$d/p/gno.land/p/t257/$q/lib.gno"
		sed -n '/^\/\/ @/,$p' "$TMP/s/$n/w.gno" | sed "s/lib\./$q./g" >> "$d/w.gno"
	done < "$b"
	acquire
	vrc=0
	out=$("$TMP/gnoprove" -verify -vacuity -o "$d/w.vpr" "$d/w.gno" 2>&1) || vrc=$?
	release
	other=$(printf '%s\n' "$out" | grep -E '^verified |^conditional |[Pp]arse error|[Tt]ype error|timed out|timeout|UNREACHABLE|VACUOUS|INCONCLUSIVE' | grep -vi warning | head -2 | tr '\n' ' ')
	while read -r n; do
		vm=$(cat "$TMP/s/$n/vm.out")
		mine=$(printf '%s\n' "$out" | grep -E "in shape_$n:|of shape_$n might" || true)
		bad=$(printf '%s\n' "$mine" | grep -E 'Exhale might fail|Inhale might fail|might not be injective' | head -2 | tr '\n' ' ')
		post=$(printf '%s\n' "$mine" | grep "Postcondition of shape_$n might not hold" || true)
		if [ "$vrc" = 0 ] || [ -n "$other$bad" ] || [ -z "$mine" ]; then
			row "$n bug vm=$vm prover (rc $vrc): ${other:-${bad:-no postcondition failure}}"
		elif [ -n "$post" ] && ! printf '%s\n' "$post" | grep -qi 'insufficient permission'; then
			row "$n frame vm=$vm Postcondition of shape_$n might not hold"
		else
			row "$n noperm vm=$vm $(printf '%s\n' "$mine" | grep -i 'insufficient permission' | head -1 | sed 's|^.*w\.gno:[0-9]*: ||')"
		fi
	done < "$b"
	[ -z "${SHAPES_PROGRESS:-}" ] || echo "$(date +%Y-%m-%dT%H:%M) foreign-sweep $(basename "$b")" >> "$SHAPES_PROGRESS"
done
sort "$TMP/SHAPES-FOREIGN" > oracle/SHAPES-FOREIGN
grep -E '^[a-z0-9_]+ bug ' oracle/SHAPES-FOREIGN || true
c() { grep -c -E "^[a-z0-9_]+ $1 " oracle/SHAPES-FOREIGN || true; }
bugs=$(c bug)
echo "shapes: $total refuse $(c refuse) frame $(c frame) noperm $(c noperm) bugs $bugs"
[ "$bugs" = 0 ] && git diff --exit-code oracle/SHAPES-FOREIGN > /dev/null
