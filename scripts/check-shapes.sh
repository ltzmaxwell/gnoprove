#!/bin/sh
# The depth-3 type-shape sweep (T211, T216): shape-gen writes ~480 witnesses;
# each is pinned on the VM (the setter's write, never 0) and then must fail its
# false "still zero" claim under the prover. A refusal must name a position;
# anything else -- panic, parse error, timeout, empty output -- is a bug.
# Writes oracle/SHAPES; the last line is
# `shapes: <n> refuse <r> frame <f> noperm <p> bugs <b>`.
set -eu
cd "$(dirname "$0")/.."

# Classify one run into an oracle row: $1 shape, $2 vm, $3 rc, $4 output,
# $5 stage (translate|verify). Only a translate run may be a refusal: exit 1
# with every line an input position and no crash.
crash='^panic: |goroutine [0-9]+ \[|gnoprove panicked|signal: killed|internal error|did not finish'
classify() {
	cn=$1; cvm=$2; crc=$3; cout=$4; cstage=${5:-verify}
	if [ "$cstage" = translate ]; then
		if [ "$crc" = 1 ] && [ -n "$cout" ] &&
			! printf '%s\n' "$cout" | grep -qiE "$crash" &&
			! printf '%s\n' "$cout" | grep -vE '^[^ ]*w\.gno:[0-9]+: ' | grep -q .; then
			echo "$cn refuse vm=$cvm $(printf '%s\n' "$cout" | head -1 | sed 's|^.*w\.gno:[0-9]*: ||')"
		else
			echo "$cn bug vm=$cvm translate (rc $crc): $(printf '%s\n' "$cout" | sed 's|^.*w\.gno:[0-9]*: ||' | head -3 | tr '\n' ' ')"
		fi
		return
	fi
	# A247/A250: only crash forms count, not gnoprove's own "nopanic" text;
	# a failed proof exits 1, so any other exit is a bug too.
	bad=$(printf '%s\n' "$cout" | grep -iE "$crash" | head -2 | tr '\n' ' ')
	post=$(printf '%s\n' "$cout" | grep -o "Postcondition of shape_$cn might not hold" | head -1)
	postperm=$(printf '%s\n' "$cout" | grep "Postcondition of shape_$cn might not hold" |
		grep -ci 'insufficient permission' || true)
	# a lost permission on the claim is sound (noperm); an exhale/inhale
	# failure of the forget itself, or an injectivity error, is not
	perm=$(printf '%s\n' "$cout" | grep -i 'insufficient permission' |
		grep -E 'Assignment|Postcondition|Precondition' |
		grep -viE 'Exhale might fail|Inhale might fail|warning' | head -2 | tr '\n' ' ')
	other=$(printf '%s\n' "$cout" | grep -E '\[[0-9]+\] |^verified |^conditional |Inhale might fail|Exhale might fail|might not be injective|[Pp]arse|[Tt]ype error|timed out|timeout' |
		grep -v "Postcondition of shape_$cn might not hold" | grep -viE '(Assignment might fail|Precondition[^.]*might not hold)\. There might be insufficient permission' | grep -vi 'warning' | head -2 | tr '\n' ' ')
	# an unreachable or vacuous body, or a backend/refusal line, is a finding
	fatal=$(printf '%s\n' "$cout" | grep -E 'UNREACHABLE|VACUOUS|NOT CHECKED FOR VACUITY|INCONCLUSIVE|refused by the backend|backend crashed|backend exited 0 with no verdict|NOPANIC: none' |
		grep -v "Postcondition of shape_$cn might not hold" | head -2 | tr '\n' ' ')
	if [ "$crc" = 1 ] && [ -z "$bad" ] && [ -z "$other" ] && [ -z "$fatal" ] && [ -n "$post" ] && [ "$postperm" = 0 ]; then
		echo "$cn frame vm=$cvm $post"
	elif [ "$crc" = 1 ] && [ -z "$bad" ] && [ -z "$other" ] && [ -z "$fatal" ] && [ -n "$perm" ]; then
		echo "$cn noperm vm=$cvm $perm"
	else
		echo "$cn bug vm=$cvm prover (rc $crc): ${bad:-${other:-${fatal:-no postcondition failure}}} $(printf '%s\n' "$cout" | tail -1)"
	fi
}

# T327: a claim failure beside UNREACHABLE/VACUOUS/... is a bug, not frame.
selftest() {
	for t in 'UNREACHABLE: 1 of 3 bodies cannot be run to the end' \
		'VACUOUS: precondition is unsatisfiable' \
		'NOT CHECKED FOR VACUITY: a probe was not checked' \
		'INCONCLUSIVE: the prover gave up' \
		'refused by the backend: bad axiom' \
		'backend crashed' \
		'NOT CHECKED FOR VACUITY (always-panicking, no nopanic clause): shape_f' \
		'NOT CHECKED FOR VACUITY (always-panicking, vacuous nopanic if): shape_f' \
		'INCONCLUSIVE (NOPANIC IF): a probe could not be decided' \
		'VACUOUS (NOPANIC IF): 1 of 3 conditions cannot hold under their requires, so the claim promises nothing: shape_f if c' \
		'backend exited 0 with no verdict; first stderr line: ' \
		'NOPANIC: none (encoding proves false)'; do
		got=$(classify t 7 1 "Postcondition of shape_t might not hold
$t")
		case "$got" in t\ bug\ *) ;; *) echo "check-shapes: self-test failed ($t): $got" >&2; return 1 ;; esac
	done
	got=$(classify f 7 1 "Postcondition of shape_f might not hold
no vacuity found: 3 nopanic conditions, each can hold as far as the prover sees")
	case "$got" in f\ frame\ *) ;; *) echo "check-shapes: self-test failed (frame): $got" >&2; return 1 ;; esac
	# T330: a refusal is only exit 1 with an input position on every line;
	# anything else nonzero is a bug, and a verified run is never a refusal.
	got=$(classify r 7 1 'r/w.gno:5: passing f to g is unsupported: it is a function value' translate)
	case "$got" in r\ refuse\ *) ;; *) echo "check-shapes: self-test failed (refusal): $got" >&2; return 1 ;; esac
	for t in 'panic: boom' '' 't/w.gno:3:7: parse error' 'timed out after 5m' \
		't/w.gno:3: internal error: boom' 't/w.gno:3: x
goroutine 1 [running]:'; do
		got=$(classify t 7 1 "$t" translate)
		case "$got" in t\ bug\ *) ;; *) echo "check-shapes: self-test failed (translate bug $t): $got" >&2; return 1 ;; esac
	done
	got=$(classify t 7 0 'verified ' verify)
	case "$got" in t\ bug\ *) ;; *) echo "check-shapes: self-test failed (verified): $got" >&2; return 1 ;; esac
	# A247: a verify run that panicked, was killed or exited != 1 is a bug.
	got=$(classify t 7 2 'Postcondition of shape_t might not hold
panic: runtime error: index out of range
goroutine 1 [running]:' verify)
	case "$got" in t\ bug\ *) ;; *) echo "check-shapes: self-test failed (verify panic): $got" >&2; return 1 ;; esac
	got=$(classify t 7 2 'Postcondition of shape_t might not hold' verify)
	case "$got" in t\ bug\ *) ;; *) echo "check-shapes: self-test failed (verify exit 2): $got" >&2; return 1 ;; esac
	got=$(classify t 7 1 'Postcondition of shape_t might not hold
signal: killed' verify)
	case "$got" in t\ bug\ *) ;; *) echo "check-shapes: self-test failed (verify killed): $got" >&2; return 1 ;; esac
}
selftest || exit 1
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
		[ "$waited" -lt 600 ] || { echo "check-shapes: BLOCKED prover busy" >&2; exit 1; }
		sleep 5
		waited=$((waited + 5))
	done
	rm -f /tmp/prover-free
	held=1
}
go build -o "$TMP/gnoprove" .
go run ./shape-gen -out "$TMP/s" > /dev/null
total=$(ls "$TMP/s" | wc -l | tr -d ' ')
: > "$TMP/SHAPES"
i=0
for d in "$TMP"/s/*/; do
	d=${d%/}
	n=$(basename "$d")
	i=$((i + 1))
	vm=$(cd "$d/vm" && perl -e 'alarm 60; exec @ARGV' "$BIN" run main.gno 2>&1 | tail -1) || true
	case "$vm" in '' | *[!0-9]*) echo "$n bug vm=? gno run: $vm" >> "$TMP/SHAPES"; continue ;; esac
	# T330: cyc shapes translate on purpose (T220), so they verify like any
	# other shape; a refusal is judged by classify, not by one message.
	rc=0
	out=$("$TMP/gnoprove" -o "$d/w.vpr" "$d/w.gno" 2>&1) || rc=$?
	if [ "$vm" = 0 ]; then
		echo "$n bug vm=0 the VM agrees with the false claim" >> "$TMP/SHAPES"
	elif [ "$rc" != 0 ]; then
		classify "$n" "$vm" "$rc" "$out" translate >> "$TMP/SHAPES"
	else
		acquire
		vrc=0
		vout=$("$TMP/gnoprove" -verify -vacuity -o "$d/w.vpr" "$d/w.gno" 2>&1) || vrc=$?
		release
		classify "$n" "$vm" "$vrc" "$vout" verify >> "$TMP/SHAPES"
	fi
	if [ -n "${SHAPES_PROGRESS:-}" ] && [ $((i % 20)) = 0 ]; then
		echo "$(date +%Y-%m-%dT%H:%M) sweep $i/$total" >> "$SHAPES_PROGRESS"
	fi
done
sed "s|$TMP/s/||g; s|$TMP/||g; s|$TMP||g" "$TMP/SHAPES" | sort > oracle/SHAPES
grep -E '^[a-z0-9_]+ bug ' oracle/SHAPES || true
c() { grep -c -E "^[a-z0-9_]+ $1 " oracle/SHAPES || true; }
bugs=$(c bug)
echo "shapes: $total refuse $(c refuse) frame $(c frame) noperm $(c noperm) bugs $bugs"
[ "$bugs" = 0 ] && git diff --exit-code oracle/SHAPES > /dev/null
