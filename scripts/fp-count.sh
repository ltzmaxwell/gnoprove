#!/bin/sh
# Count open false proofs from fp/LIST.
# -check rebuilds and re-runs every witness; -selftest proves -check catches
# each defect; -vm runs every vm_test with $GNOBIN.
set -eu
cd "$(dirname "$0")/.."
LIST=fp/LIST
MODE=
case "${1:-}" in
-check) MODE=check ;;
-selftest) MODE=selftest ;;
-vm) MODE=vm ;;
'') ;;
*) echo "usage: fp-count.sh [-check|-selftest|-vm]" >&2; exit 2 ;;
esac

if [ "${FPCOUNT_BIN:-}" != "" ]; then
	BIN=$FPCOUNT_BIN
elif [ "$MODE" = check ] || [ "$MODE" = selftest ]; then
	GOCACHE=${GOCACHE:-$PWD/.gocache} go build -o gnoprove . || {
		echo "fp-count: build failed" >&2
		exit 1
	}
	BIN=$PWD/gnoprove
else
	BIN=$PWD/gnoprove
fi

# classify <output> <rc>: VERIFIES, FAILS, REFUSED or ERROR.
# FAILS requires the tool's own verification-failed line ("might not hold", "Assignment might fail", "Inhale might fail", "Unfolding ... might fail");
# a parse error, INTERNAL, timeout, crash ("panic:", not the "nopanic:" of a promise) or anything else is ERROR.
classify() {
	if [ "$2" -eq 0 ] && grep -qE '^(verified|conditional) ' "$1"; then
		echo VERIFIES
	elif grep -qE 'INTERNAL|internal error|failed its own structural|(^|[^o])panic:|timed out|backend crashed|crash(ed)?' "$1"; then
		echo ERROR
	elif grep -qE 'might not hold|(Assignment|Inhale|(Unf|F)olding .*) might fail' "$1"; then
		echo FAILS
	elif grep -qE 'VACUOUS|vacuously|promises nothing|no state satisfies|needs a location|cannot be satisfied|refus|unsupported|not supported|attached to nothing|a ghost block holds no contract|panics on the GnoVM' "$1"; then
		echo REFUSED
	else
		echo ERROR
	fi
}

tmp=$(mktemp -d "${TMPDIR:-/tmp}/fp-count.XXXXXX")
trap 'rm -rf "$tmp"' EXIT
bad=0
total=0 open=0 closed=0
: >"$tmp/names"
: >"$tmp/vmseen"
: >"$tmp/rows"
while IFS= read -r line; do
	case "$line" in ''|'#'*) continue ;; esac
	set -f
	set -- $line
	set +f
	[ $# -ge 6 ] || { echo "fp-count: short row: $line" >&2; bad=1; continue; }
	name=$1 id=$2 status=$3 verdict=$4 vm=$5 mode=$6
	printf '%s\n' "$name" >>"$tmp/names"
	printf '%s %s %s %s %s\n' "$name" "$status" "$verdict" "$vm" "$mode" >>"$tmp/rows"
	total=$((total + 1))
	if [ ! -d "fp/$name" ]; then
		echo "fp-count: row $name has no fp/$name/" >&2
		bad=1
	fi
	case "$mode" in
	plain) [ -f "fp/$name/witness.gno" ] || { echo "fp-count: missing witness fp/$name/witness.gno" >&2; bad=1; } ;;
	dir:*) [ -d "fp/$name/${mode#dir:}" ] || { echo "fp-count: missing witness dir fp/$name/${mode#dir:}" >&2; bad=1; } ;;
	realms:*) [ -d "fp/$name/${mode#realms:}" ] || { echo "fp-count: missing realm dir fp/$name/${mode#realms:}" >&2; bad=1; } ;;
	*) echo "fp-count: bad mode $mode for $name" >&2; bad=1 ;;
	esac
	if [ "$vm" != "-" ]; then
		if [ "$vm" != "fp/$name/vm_test.gno" ]; then
			echo "fp-count: $name vm path is not fp/$name/vm_test.gno: $vm" >&2
			bad=1
		fi
		[ -f "$vm" ] || { echo "fp-count: missing VM test $vm for $name" >&2; bad=1; }
		printf '%s\n' "$vm" >>"$tmp/vmseen"
	fi
	case "$status" in
	open) open=$((open + 1)) ;;
	closed)
		closed=$((closed + 1))
		[ "$vm" != "-" ] || { echo "fp-count: closed row $name has no VM test" >&2; bad=1; }
		case "$verdict" in
		FAILS|REFUSED) ;;
		*) echo "fp-count: closed row $name has verdict $verdict" >&2; bad=1 ;;
		esac
		;;
	*) echo "fp-count: row $name has status $status" >&2; bad=1 ;;
	esac
done <"$LIST"

if [ "$MODE" = "" ]; then
	while read -r rname rstatus rverdict rvm rmode; do
		printf '%s %s %s\n' "$rname" "$rstatus" "$rverdict"
	done <"$tmp/rows"
fi

# no two rows share a name or a VM test
dups=$(sort "$tmp/names" | uniq -d)
[ -z "$dups" ] || { for d in $dups; do echo "fp-count: duplicate row name: $d" >&2; done; bad=1; }
# every fp/ dir needs a row
for d in fp/*/; do
	[ -d "$d" ] || continue
	n=$(basename "$d")
	grep -qx "$n" "$tmp/names" || { echo "fp-count: fp/$n/ has no LIST row" >&2; bad=1; }
done
# no two rows share a vm_test
if [ -s "$tmp/vmseen" ]; then
	shared=$(sort "$tmp/vmseen" | uniq -d)
	[ -z "$shared" ] || { echo "fp-count: shared VM test: $shared" >&2; bad=1; }
fi

if [ "$MODE" = check ] && [ "$bad" = 0 ]; then
	: >"$tmp/work"
	while read -r name status verdict vm mode; do
		printf '%s %s\n' "$name" "$mode" >>"$tmp/work"
	done <"$tmp/rows"
	cat >"$tmp/one.sh" <<'EOS'
#!/bin/sh
root=$1; bin=$2; tmp=$3; name=$4; mode=$5
out=$tmp/$name.out
case "$mode" in
plain) # with a rules file beside the witness, that one's promises
	set -- "$root/fp/$name/witness.gno"
	[ ! -f "$root/fp/$name/witness.spec.gno" ] || set -- -spec "$root/fp/$name/witness.spec.gno" "$@"
	"$bin" -verify -vacuity -o "$tmp/$name.vpr" "$@" >"$out" 2>&1 ;;
dir:*) "$bin" -verify -vacuity -o "$tmp/$name.vpr" "$root/fp/$name/${mode#dir:}" >"$out" 2>&1 ;;
realms:*) "$bin" -verify -vacuity -realms "$root/fp/$name/${mode#realms:}" -o "$tmp/$name.realms" >"$out" 2>&1 ;;
esac
rc=$?
printf '%s %s\n' "$name" "$rc" >"$tmp/$name.rc"
EOS
	chmod +x "$tmp/one.sh"
	: >"$tmp/mismatch"
	xargs -P3 -n2 "$tmp/one.sh" "$PWD" "$BIN" "$tmp" <"$tmp/work"
	while read -r name status verdict vm mode; do
		rc=$(awk '{print $2}' "$tmp/$name.rc")
		got=$(classify "$tmp/$name.out" "$rc")
		# ERROR is often a time limit: a faster machine may say FAILS, never VERIFIES
		[ "$got" = "$verdict" ] || [ "$verdict $got" = "ERROR FAILS" ] || printf '%s got=%s listed=%s\n' "$name" "$got" "$verdict" >>"$tmp/mismatch"
	done <"$tmp/rows"
	if [ -s "$tmp/mismatch" ]; then
		while IFS= read -r m; do echo "fp-count: verdict changed: $m" >&2; done <"$tmp/mismatch"
		bad=1
	fi
fi

if [ "$MODE" = vm ]; then
	[ -n "${GNOBIN:-}" ] || { echo "fp-count: -vm needs GNOBIN" >&2; exit 2; }
	while read -r name status verdict vm mode; do
		[ "$vm" != "-" ] || continue
		out=$tmp/vm.$name
		vd=$tmp/vmd.$name
		rm -rf "$vd"; mkdir -p "$vd"
		cp "fp/$name"/*.gno "$vd"/ 2>/dev/null || true
		rm -f "$vd/witness.spec.gno" # the rules file is not part of the package
		if [ ! -f "fp/$name/witness.gno" ] && [ -f "fp/$name/realms/witness.gno" ]; then # the realm and what it imports
			cp -R "fp/$name/realms/." "$vd"/
			: >"$vd/gnowork.toml"
			for f in "$vd"/*.gno; do # another realm goes in a folder of its own
				path=$(sed -n 's|^// PKGPATH: ||p' "$f" | head -1)
				[ -n "$path" ] && [ "$(basename "$f")" != witness.gno ] || continue
				d=$vd/$(basename "$f" .gno); mkdir "$d"; mv "$f" "$d"/
				printf 'module = "%s"\n' "$path" >"$d/gnomod.toml"
			done
		fi
		pkg=$(awk '/^package /{print $2; exit}' "$vd/vm_test.gno" 2>/dev/null || true)
		if [ -n "$pkg" ] && [ ${#pkg} -lt 2 ]; then
			for f in "$vd"/*.gno; do sed "s/^package $pkg\$/package zz/" "$f" >"$f.new" && mv "$f.new" "$f"; done
			pkg=zz
		fi
		# A library runs as one, for the VM freezes those; the module file says so first.
		path=$(sed -n 's|^module = "\(gno\.land/p/.*\)"|\1|p' "fp/$name/gnomod.toml" 2>/dev/null || true)
		[ -n "$path" ] || path=$(sed -n 's|^// PKGPATH: \(gno\.land/p/.*\)|\1|p' "$vd/witness.gno" 2>/dev/null | head -1)
		printf 'module = "%s"\n' "${path:-gno.land/r/$pkg}" >"$vd/gnomod.toml"
		# A test with a path of its own is another package, which calls the witness.
		run=.
		by=$(sed -n 's|^// PKGPATH: ||p' "$vd/vm_test.gno" 2>/dev/null | head -1)
		if [ -n "$by" ]; then
			run=./caller
			mkdir "$vd/caller"; mv "$vd/vm_test.gno" "$vd/caller"/
			printf 'module = "%s"\n' "$by" >"$vd/caller/gnomod.toml"
			: >"$vd/gnowork.toml"
		fi
		( cd "$vd" && "$GNOBIN" test $run ) >"$out" 2>&1 || true
		# "// PANICS: text": the VM stops the test with that panic.
		want=$(sed -n 's|^// PANICS: ||p' "$vm")
		if { [ -n "$want" ] && ! grep -qF "$want" "$out"; } || { [ -z "$want" ] && ! grep -q '^ok' "$out"; }; then
			if [ "$status" = closed ]; then
				echo "fp-count: closed row $name VM test failed" >&2
				sed -n '1,6p' "$out" >&2
				bad=1
			else
				echo "fp-count: note: open row $name VM test does not pass" >&2
			fi
		fi
	done <"$tmp/rows"
fi

if [ "$MODE" = selftest ]; then
	st=$tmp/selftest
	mkdir -p "$st/fp/aa" "$st/fp/bb" "$st/scripts"
	cp scripts/fp-count.sh "$st/scripts/"
	printf 'package aa\n\n// @ ensures result == 1\nfunc One() int { return 1 }\n' >"$st/fp/aa/witness.gno" # verifies, always
	printf 'package aa\n\nimport "testing"\n\nfunc TestNothing(t *testing.T) {}\n' >"$st/fp/aa/vm_test.gno"
	cp fp/range_subject_append/witness.gno "$st/fp/bb/witness.gno"
	cp fp/range_subject_append/vm_test.gno "$st/fp/bb/vm_test.gno"
	pass=0; fail=0
	try() { # desc expect message
		desc=$1; expect=$2; msg=$3
		if ( cd "$st" && FPCOUNT_BIN=$BIN sh scripts/fp-count.sh -check ) >"$tmp/st.out" 2>&1; then got=ok; else got=bad; fi
		if [ "$got" != "$expect" ]; then
			echo "fp-count: selftest: $desc expected $expect got $got" >&2; fail=1
		elif [ -n "$msg" ] && ! grep -qF "$msg" "$tmp/st.out"; then
			echo "fp-count: selftest: $desc did not print '$msg'" >&2; fail=1
		else
			pass=$((pass + 1))
		fi
	}
	clean="aa T1 open VERIFIES - plain
bb T2 closed FAILS fp/bb/vm_test.gno plain"
	printf '%s\n' "$clean" >"$st/fp/LIST"
	try "clean copy" ok ""
	printf '%s\n' "aa T1 closed VERIFIES fp/aa/vm_test.gno plain
bb T2 closed FAILS fp/bb/vm_test.gno plain" >"$st/fp/LIST"
	try "closed row VERIFIES" bad "closed row aa has verdict VERIFIES"
	printf '%s\n' "aa T1 open VERIFIES - plain
bb T2 closed FAILS fp/bb/vm_test.gno plain
bb T2 closed FAILS fp/bb/vm_test.gno plain" >"$st/fp/LIST"
	try "duplicate row name" bad "duplicate row name: bb"
	printf '%s\n' "$clean
cc T3 open FAILS - plain" >"$st/fp/LIST"
	try "row with no dir" bad "row cc has no fp/cc/"
	mkdir -p "$st/fp/dd"
	cp fp/range_subject_append/witness.gno "$st/fp/dd/witness.gno"
	printf '%s\n' "$clean" >"$st/fp/LIST"
	try "dir with no row" bad "fp/dd/ has no LIST row"
	rm -rf "$st/fp/dd"
	printf '%s\n' "aa T1 open FAILS - plain
bb T2 closed FAILS fp/bb/vm_test.gno plain" >"$st/fp/LIST"
	try "changed verdict" bad "verdict changed: aa"
	printf '%s\n' "aa T1 open ERROR - plain
bb T2 closed FAILS fp/bb/vm_test.gno plain" >"$st/fp/LIST"
	try "no answer listed, now verified" bad "verdict changed: aa"
	mkdir -p "$st/fp/ee"
	printf 'package ee\n\n// @ ensures result == 1\nfunc F(x float64) (result int) { return 1 }\n' >"$st/fp/ee/witness.gno"
	printf '%s\n' "$clean
ee T4 open VERIFIES - plain" >"$st/fp/LIST"
	try "a conditional proof is a proof" ok ""
	rm -rf "$st/fp/ee"
	printf '%s\n' "aa T1 open VERIFIES - plain
bb T2 open ERROR - plain" >"$st/fp/LIST"
	try "no answer listed, now failing" ok ""
	mkdir -p "$st/fp/cc"
	printf 'package cc\n\nfunc App( {\n' >"$st/fp/cc/witness.gno"
	printf 'package cc\n' >"$st/fp/cc/vm_test.gno"
	printf '%s\n' "aa T1 open VERIFIES - plain
bb T2 closed FAILS fp/bb/vm_test.gno plain
cc T3 closed FAILS fp/cc/vm_test.gno plain" >"$st/fp/LIST"
	try "unparseable closed witness" bad "verdict changed: cc"
	printf '%s\n' "aa T1 closed ERROR fp/aa/vm_test.gno plain
bb T2 closed FAILS fp/bb/vm_test.gno plain" >"$st/fp/LIST"
	try "closed ERROR row" bad "closed row aa has verdict ERROR"
	printf 'package cc\n\n// @ nopanic\nfunc Div(d int) int { return 1 / d }\n' >"$st/fp/cc/witness.gno"
	printf '%s\n' "$clean
cc T3 closed FAILS fp/cc/vm_test.gno plain" >"$st/fp/LIST"
	try "broken nopanic" ok ""
	rm -rf "$st/fp/cc"
	printf '%s\n' "$clean" >"$st/fp/LIST"
	if ( cd "$st" && sh scripts/fp-count.sh ) >"$tmp/st.print" 2>&1; then
		rows=$(grep -cE '^[^ ]+ (open|closed) (VERIFIES|FAILS|REFUSED|ERROR)$' "$tmp/st.print" || true)
		want=$(grep -cv '^#' "$st/fp/LIST")
		if [ "$rows" = "$want" ] && grep -qE '^open: [0-9]+ of [0-9]+ \(closed: [0-9]+\)$' "$tmp/st.print"; then
			pass=$((pass + 1))
		else
			echo "fp-count: selftest: per-row print has $rows row lines, want $want" >&2; fail=1
		fi
	else
		echo "fp-count: selftest: per-row print run failed" >&2; fail=1
	fi
	if [ "$fail" = 0 ]; then echo "selftest: all 12 cases pass"; else bad=1; fi
fi

echo "open: $open of $total (closed: $closed)"
[ "$bad" = 0 ]
