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
i=0
for d in "$TMP"/s/*/; do
	n=$(basename "$d")
	i=$((i + 1))
	ln -sfn "$d/p" "$TMP/vmroot/examples"
	vm=$(cd "$d/vm" && perl -e 'alarm 60; exec @ARGV' "$BIN" run -root-dir "$TMP/vmroot" main.gno 2>&1 | tail -1) || true
	case "$vm" in '' | *[!0-9]*) echo "$n bug vm=? gno run: $vm" >> "$TMP/SHAPES-FOREIGN"; continue ;; esac
	case "$n" in *cyc*) must=refuse ;; *) must=frame ;; esac
	rc=0
	out=$("$TMP/gnoprove" -o "$d/w.vpr" "$d/w.gno" 2>&1) || rc=$?
	ref=$(printf '%s\n' "$out" | grep -F 'whose reach the model cannot bound' | head -1 | sed 's|^.*w\.gno:[0-9]*: ||')
	# Any shape may refuse (sound whatever the text); cyc ones must.
	if [ "$vm" = 0 ]; then
		echo "$n bug vm=0 the VM agrees with the false claim" >> "$TMP/SHAPES-FOREIGN"
	elif [ "$rc" != 0 ] && [ -n "$ref" ]; then
		echo "$n refuse vm=$vm $ref" >> "$TMP/SHAPES-FOREIGN"
	elif [ "$must" = refuse ]; then
		echo "$n bug vm=$vm must refuse, got (rc $rc): $(printf '%s\n' "$out" | grep -v '^[A-Z-]* (' | sed 's|^.*w\.gno:[0-9]*: ||' | head -3 | tr '\n' ' ')" >> "$TMP/SHAPES-FOREIGN"
	elif [ "$rc" != 0 ]; then
		echo "$n bug vm=$vm translation failed: $(printf '%s\n' "$out" | sed 's|^.*w\.gno:[0-9]*: ||' | head -3 | tr '\n' ' ')" >> "$TMP/SHAPES-FOREIGN"
	else
		acquire
		vrc=0
		vout=$("$TMP/gnoprove" -verify -o "$d/w.vpr" "$d/w.gno" 2>&1) || vrc=$?
		release
		post=$(printf '%s\n' "$vout" | grep -o "Postcondition of shape_$n might not hold" | head -1)
		postperm=$(printf '%s\n' "$vout" | grep "Postcondition of shape_$n might not hold" |
			grep -ci 'insufficient permission' || true)
		perm=$(printf '%s\n' "$vout" | grep -i 'insufficient permission' |
			grep -E 'Assignment|Postcondition|Precondition' |
			grep -viE 'Exhale might fail|Inhale might fail|warning' | head -2 | tr '\n' ' ')
		other=$(printf '%s\n' "$vout" | grep -E '\[[0-9]+\] |^verified |Inhale might fail|Exhale might fail|might not be injective|[Pp]arse|[Tt]ype error|timed out|timeout' |
			grep -v "Postcondition of shape_$n might not hold" | grep -viE '(Assignment might fail|Precondition[^.]*might not hold)\. There might be insufficient permission' | grep -vi 'warning' | head -2 | tr '\n' ' ')
		if [ "$vrc" != 0 ] && [ -z "$other" ] && [ -n "$post" ] && [ "$postperm" = 0 ]; then
			echo "$n frame vm=$vm $post" >> "$TMP/SHAPES-FOREIGN"
		elif [ "$vrc" != 0 ] && [ -z "$other" ] && [ -n "$perm" ]; then
			echo "$n noperm vm=$vm $perm" >> "$TMP/SHAPES-FOREIGN"
		else
			echo "$n bug vm=$vm prover (rc $vrc): ${other:-no postcondition failure} $(printf '%s\n' "$vout" | tail -1)" >> "$TMP/SHAPES-FOREIGN"
		fi
	fi
	if [ -n "${SHAPES_PROGRESS:-}" ] && [ $((i % 20)) = 0 ]; then
		echo "$(date +%Y-%m-%dT%H:%M) foreign-sweep $i/$total" >> "$SHAPES_PROGRESS"
	fi
done
sort "$TMP/SHAPES-FOREIGN" > oracle/SHAPES-FOREIGN
grep -E '^[a-z0-9_]+ bug ' oracle/SHAPES-FOREIGN || true
c() { grep -c -E "^[a-z0-9_]+ $1 " oracle/SHAPES-FOREIGN || true; }
bugs=$(c bug)
echo "shapes: $total refuse $(c refuse) frame $(c frame) noperm $(c noperm) bugs $bugs"
[ "$bugs" = 0 ] && git diff --exit-code oracle/SHAPES-FOREIGN > /dev/null
