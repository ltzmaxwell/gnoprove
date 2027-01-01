#!/bin/sh
# Build the front-end and run it over testdata. `sh scripts/run.sh -positive` stops
# after the proofs and the certificate rechecks (what ci.sh prover runs);
# -golden runs the golden cases only, without the unit tests.
#
# Set Z3=<dir containing a newer z3> to use it instead of the image's 4.16;
# on 5.3.2 the quantified-permission proofs behave very differently.
#
# LOCAL=1 runs the native prover (sh get-solver.sh) instead of Docker: daily
# use, with warm JVMs (GNOPROVE_WARM=0 turns them off). The run before a
# release is Docker's, with GNOPROVE_CACHE=off.
# PART=i/n (part.sh) runs every n-th proof; the unit tests go with part 1.
# A mismatch is noted and the run goes on; the list and exit 1 come at the end.
set -e
cd "$(dirname "$0")/.."
. scripts/part.sh
POSITIVE= GOLDEN=
[ "${1:-}" = -positive ] && POSITIVE=1
[ "${1:-}" = -golden ] && POSITIVE=1 GOLDEN=1
UNIT=1; { [ -n "$GOLDEN" ] || [ "$part" != 1 ]; } && UNIT=
[ -z "$UNIT" ] || go vet ./...
# Seconds, and no Docker: the golden files say what the output is, the
# refusal tests say where it declines to guess. Everything below needs
# the backend and takes an hour, so a change that breaks the translation
# should be caught here and not there.
[ -z "$UNIT" ] || go test -timeout 30m ./...
go build -o gnoprove .
Z3FLAG=""
[ -n "$Z3" ] && Z3FLAG="-z3 $Z3"
[ "${LOCAL:-}" = 1 ] && export GNOPROVE_LOCAL=1 GNOPROVE_WARM="${GNOPROVE_WARM:-1}"

fails=$(mktemp)
# A timeout is waited for once a round (the prefetch's), never cached.
GNOPROVE_ROUND=$(mktemp -d); export GNOPROVE_ROUND
bad() { echo "run.sh: FAIL: $*"; printf '%s\n' "$*" >> "$fails"; }
# ask <gnoprove arguments>: sets out and rc. The native prover is marked
# experimental and never says "verified"; here its wording is read as that, and
# so is the "conditional" of a proof outside the tested range.
ask() {
	rc=0
	out=$(./gnoprove "$@" 2>&1) || rc=$?
	out=$(printf '%s\n' "$out" | sed '/^conditional [0-9]/{s/^conditional /verified /;s/ (outside the tested range: [^)]*)$//;}')
	[ "${LOCAL:-}" = 1 ] || return 0
	out=$(printf '%s\n' "$out" | awk '
		/^experimental check passed: / {
			sub(/^experimental check passed: /, "verified ")
			if ($2 == $4 && $6 == "(full)") $0 = "verified " $2 " functions"
		}
		{ print }')
}
# recheck <certificate> <flags and file...>: Docker only, since a certificate
# names the image its verdict came from.
recheck() {
	mine || return 0
	if [ "${LOCAL:-}" = 1 ]; then echo "run.sh: $1: not rechecked (LOCAL=1)"; return 0; fi
	./gnoprove -recheck "$@" || { echo "run.sh: $1 failed once, asking again"; ./gnoprove -recheck "$@"; } ||
		bad "$1: the certificate does not recheck"
}
# must <command...>: the command must succeed.
must() { "$@" || bad "$* (exit $?)"; }
# mustfail <gnoprove arguments>: the prover must report a failed proof.
# mustfail N ARGS: at least N functions fail; a file the backend cannot read fails none.
mustfail() {
	want=$1; shift
	mine || return 0
	acquire
	out=$(./gnoprove "$@" 2>&1) && bad "$*: passed, and it is false"
	release
	n=$(printf '%s\n' "$out" | grep -E 'might (not hold|fail)' | sed -n 's/^[^ ]*:[0-9]*: in \([^:]*\):.*/\1/p' | sort -u | wc -l | tr -d ' ')
	[ "$n" -ge "$want" ] || { printf '%s\n' "$out"; bad "$*: $n functions fail, not $want"; }
}
finish() {
	n=$(wc -l < "$fails" | tr -d ' ')
	keepcalls
	echo "run.sh: part $part/$parts: $taken of $turn proofs"
	[ "$n" = 0 ] && { echo "run.sh: every proof as run.want says"; exit 0; }
	echo "run.sh: $n mismatches:"; cat "$fails"; exit 1
}
# A full run's calls replace the record; a shorter one leaves it whole.
keepcalls() { [ -z "$POSITIVE" ] && [ "$parts" = 1 ] && [ -s "$calls.new" ] && mv "$calls.new" "$calls"; rm -f "$calls.new"; }
# Minutes and no prover: a clause or method no file holds any more.
sh scripts/check-clauses.sh || bad "check-clauses.sh: expectations that can never match"

# One Silicon at a time on a shared machine: wait for /tmp/prover-free.
held=0
release() { if [ "$held" = 1 ]; then touch /tmp/prover-free; held=0; fi; }
trap 'release; rm -rf "$fails" "$GNOPROVE_ROUND"' EXIT
trap 'release; exit 130' INT TERM
acquire() {
	until [ -e /tmp/prover-free ] && { [ "${LOCAL:-}" = 1 ] ||
		[ "$(docker ps --filter name=gnoprove- --format '{{.Names}}' | grep -v '^gnoprove-warm-' | grep -c . || true)" = 0 ]; }; do
		sleep 5
	done
	rm -f /tmp/prover-free
	held=1
}
# The last full run's calls, replayed in parallel to fill the verdict cache;
# everything below then asks them in order. PREFETCH=0 skips it.
calls=$PWD/.gnoprove-calls
if [ "${PREFETCH:-1}" = 1 ] && [ -s "$calls" ] && [ "${GNOPROVE_CACHE:-}" != off ]; then
	acquire
	./gnoprove -prefetch "$calls" || true
	release
fi
: > "$calls.new"
export GNOPROVE_RECORD="$calls.new"
# prove <flags> <file>: the failing methods must be exactly run.want's line
# for <file>; a file not in run.want must print "verified N functions"
# (under -partial, "verified N of M functions": the rest did not translate).
prove() { mine || return 0; prove1 "$@"; }
prove1() {
	for f; do :; done
	ok='^verified [0-9]+ functions$'
	case " $* " in *" -partial "*|*" -safety "*) ok='^verified [0-9]+ (of [0-9]+ )?functions' ;; esac
	# `name?` in run.want: a solver that is unstable on that method may fail it
	# or not; the file's other names are still exact.
	listed=$(awk -v f="$f" '$1 == f { $1 = ""; print }' run.want | tr ' ' '\n' | sed '/^$/d' | sort -u)
	acquire
	ask "$@"
	# A failure of a file that should verify may be one unlucky run, or a stored
	# one: ask once more. A proof found then is as good as any.
	if [ -z "$listed" ] && [ "$rc" != 0 ]; then
		echo "run.sh: $f failed once, asking again: $(printf '%s\n' "$out" | grep -m1 -E 'might (not|fail)|timeout')"
		ask -no-cache "$@"
	fi
	release
	printf '%s\n' "$out"
	opt=" $(printf '%s\n' "$listed" | sed -n 's/?$//p' | tr '\n' ' ') "
	want=$(printf '%s\n' "$listed" | grep -v '?$' | tr '\n' ' ')
	vpr=$(printf '%s\n' "$out" | sed -n "s|^$f -> \(.*\) ([0-9]* lines)\$|\1|p" | tail -1)
	got=
	if [ -n "$vpr" ] && [ -f "$vpr" ]; then
		got=$(printf '%s\n' "$out" | grep -F -- "$f" | grep -vi -- warning |
			sed -n 's/.*: in \([A-Za-z0-9_]*\): .*/\1/p' | sort -u | tr '\n' ' ')
		if [ -z "$got" ]; then
			got=$(printf '%s\n' "$out" | grep -F -- "$f:" | grep -F -- '.vpr@' | grep -vi -- warning |
				sed -n 's/.*\.vpr@\([0-9]*\)\..*/\1/p' | sort -un |
				awk -v vpr="$vpr" 'BEGIN { while ((getline l < vpr) > 0) { n++; if (match(l, /^(method|function|predicate) [A-Za-z0-9_]+/)) cur = substr(l, RSTART, RLENGTH); name[n] = cur } }
					{ split(name[$1], a, " "); print (a[2] == "" ? "line" $1 : a[2]) }' | sort -u | tr '\n' ' ')
		fi
	fi
	all=$got
	got=$(for g in $got; do printf '%s\n' "$opt" | grep -qF -- " $g " || printf '%s ' "$g"; done)
	# A file whose every listed name is `name?` may verify; a run that fails
	# without naming a method (a crash) is never an expected failure.
	if [ -z "$listed" ] || { [ -z "$want" ] && [ "$rc" = 0 ]; }; then
		printf '%s\n' "$out" | grep -E -- "$ok" > /dev/null && [ "$rc" = 0 ] ||
			{ bad "$f: no \"verified N functions\" (failing: ${got:-none mapped})"; return 0; }
	elif [ "$got" != "$want" ] || [ "$rc" = 0 ] || [ -z "$all" ]; then
		bad "$f: run.want expects failing [${want% }], got [${got% }] (exit $rc)"; return 0
	else
		echo "run.sh: $f: expected failures only: ${all% }"
	fi
}

# provemsg <flags> <file> <clause>: prove <flags> <file> (run.want's line must
# hold) and also require the failure to name a vpr line holding <clause>: the
# generated contract text. run.want pins the method, this pins what it failed.
provemsg() {
	mine || return 0
	n=$#
	eval "clause=\${$n}"
	eval "file=\${$((n-1))}"
	flags=
	i=0
	for a; do
		i=$((i+1))
		[ $i -le $((n-2)) ] && flags="$flags $a"
	done
	prove1 $flags "$file"
	hit=$(printf '%s\n' "$out" | grep -F -- '    generated: ' | grep -F -- "$clause" | head -1)
	if [ -z "$hit" ]; then
		hit=$(printf '%s\n' "$out" | grep -F -- "$file:" | grep -F -- '.vpr@' | grep -vi -- warning |
			sed -n 's/.*\.vpr@\([0-9]*\)\..*/\1/p' |
			while read -r l; do sed -n "${l}p" "$vpr"; done | grep -F -- "$clause" | head -1)
	fi
	[ -n "$hit" ] ||
		{ bad "$file: no prover error on a vpr line containing [$clause]"; return 0; }
	echo "run.sh: $file: pinned clause: $clause"
}

# realms <dir> [method [message]]: prove each .gno of <dir> as one realm. With
# no method the run must exit 0; with method (and an optional message the
# failing line must contain) the run must fail in exactly that method.
# refuses captures first: `| grep -q` can exit early and kill the writer (141).
refuses() {
	out=$(./gnoprove "$1" 2>&1 || true)
	printf '%s\n' "$out" | grep -F -- "${2:-self-referring type}" > /dev/null ||
		{ bad "$1: no refusal (${2:-self-referring type})"; return 0; }
	echo "run.sh: $1: refused"
}

realms() {
	mine || return 0
	d=$1; shift
	method=${1:-}; message=${2:-}
	acquire
	o=$(mktemp -d)
	ask -realms "$d" -verify -vacuity $Z3FLAG -o "$o"
	release
	rm -rf "$o"
	printf '%s\n' "$out"
	if [ -z "$method" ]; then
		{ [ "$rc" = 0 ] && printf '%s\n' "$out" | grep -E '^verified [0-9]+' > /dev/null; } ||
			{ bad "$d: realms did not verify (exit $rc)"; return 0; }
		echo "run.sh: $d: realms verified"
	else
		[ "$rc" != 0 ] || { bad "$d: expected failing [$method], but the run passed"; return 0; }
		got=$(printf '%s\n' "$out" | grep -vi warning | sed -n 's/.*: in \([A-Za-z0-9_]*\): .*/\1/p' | sort -u | tr '\n' ' ')
		want="$method "
		[ "$got" = "$want" ] ||
			{ bad "$d: expected failing [${want% }], got [${got% }] (exit $rc)"; return 0; }
		if [ -n "$message" ]; then
			printf '%s\n' "$out" | grep -vi warning | grep -E ": in ${method}: " | grep -F -- "$message" > /dev/null ||
				{ bad "$d: no failure of $method contains [$message]"; return 0; }
			echo "run.sh: $d: expected failure only: $method ($message)"
		else
			echo "run.sh: $d: expected failures only: ${want% }"
		fi
	fi
}
echo "--- golden cases (docs/golden): each good file verifies, each broken twin fails in the function its page names"
# golden: grc20 (docs/golden/grc20/README.md)
prove -verify -vacuity $Z3FLAG docs/golden/grc20/grc20.gno
provemsg -verify -vacuity $Z3FLAG docs/golden/grc20/broken_transfer.gno 'res0 == null ==> amount >= 0 && old(bal(led.PrivateLedger_balances, from)) >= amount && bal(led.PrivateLedger_balances, from)'
provemsg -verify -vacuity $Z3FLAG docs/golden/grc20/broken_mint.gno 'res0 == null ==> amount >= 0 && bal(led.PrivateLedger_balances, addr) == old(bal(led.PrivateLedger_balances, addr)) + amount'
provemsg -verify -vacuity $Z3FLAG docs/golden/grc20/broken_transfer_reports_error.gno 'old(bal(led.PrivateLedger_balances, from)) >= amount ==> res0 == null'
provemsg -verify -vacuity $Z3FLAG docs/golden/grc20/broken_transfer_from_moves.gno 'bal(led.PrivateLedger_balances, owner) == old(bal(led.PrivateLedger_balances, owner)) - amount'
provemsg -verify -vacuity $Z3FLAG docs/golden/grc20/broken_transfer_from_spends.gno 'bal(led.PrivateLedger_allowances, allowanceKey(owner, spender)) == old(bal(led.PrivateLedger_allowances, allowanceKey(owner, spender))) - amount'
provemsg -verify -vacuity $Z3FLAG docs/golden/grc20/broken_transfer_from_other_allowance.gno 'k != allowanceKey(owner, spender) ==> bal(led.PrivateLedger_allowances, k) == old(bal(led.PrivateLedger_allowances, k))'
provemsg -verify -vacuity $Z3FLAG docs/golden/grc20/broken_transfer_from_other_balance.gno 'bal(led.PrivateLedger_balances, owner) == old(bal(led.PrivateLedger_balances, owner)) - amount'
provemsg -verify -vacuity $Z3FLAG docs/golden/grc20/broken_transfer_from_frame.gno 'k != owner && k != to ==> bal(led.PrivateLedger_balances, k) == old('
provemsg -verify -vacuity $Z3FLAG docs/golden/grc20/broken_panicking_transfer.gno '// nopanic: panic'
recheck docs/golden/grc20/certificate.json -pkgpath gno.land/p/nt/grc20/v0 $Z3FLAG docs/golden/grc20/grc20.gno
# notproved_mint_always_error.gno verifies by design (see README: Not proved here)
# notproved_burn_always_error.gno verifies by design (see README: Not proved here)
# golden: grc721 (docs/golden/grc721/README.md)
prove -verify -vacuity $Z3FLAG docs/golden/grc721/grc721.gno
provemsg -verify -vacuity $Z3FLAG docs/golden/grc721/broken_getapproved_returns_zero.gno 'ensures (res1 == null ==> stored(tok.Token_ledger.PrivateLedger_owners, tid) != null && stored(tok.Token_ledger.PrivateLedger_tokenApprovals, tid) == boxN_address(res0))'
provemsg -verify -vacuity $Z3FLAG docs/golden/grc721/broken_isapproved_swapped.gno 'ensures res0 == (stored(tok.Token_ledger.PrivateLedger_operatorApprovals, operatorKey(owner, operator)) == boxBool(true))'
provemsg -verify -vacuity $Z3FLAG docs/golden/grc721/broken_getapproved_always_error.gno 'ensures (stored(tok.Token_ledger.PrivateLedger_owners, tid) != null && stored(tok.Token_ledger.PrivateLedger_tokenApprovals, tid) != null ==> res1 == null'
provemsg -verify -vacuity $Z3FLAG docs/golden/grc721/broken_ownerof_panics.gno '// nopanic: panic'
# golden: ownable (docs/golden/ownable/README.md)
prove -verify -vacuity $Z3FLAG docs/golden/ownable/ownable.gno
provemsg -verify -vacuity $Z3FLAG docs/golden/ownable/broken_ownedby.gno 'res0 == (addr == o.Ownable_owner)'
provemsg -verify -vacuity $Z3FLAG docs/golden/ownable/broken_constructor.gno 'res0.Ownable_owner == addr'
provemsg -verify -vacuity $Z3FLAG docs/golden/ownable/broken_nil_owner.gno 'o == null ==> res0 == false'
provemsg -verify -vacuity $Z3FLAG docs/golden/ownable/broken_always_panics.gno '// nopanic: panic'
provemsg -verify -vacuity $Z3FLAG docs/golden/ownable/broken_assert_panics.gno '// nopanic: panic'
recheck docs/golden/ownable/certificate.json -pkgpath gno.land/p/nt/ownable/v0 $Z3FLAG docs/golden/ownable/ownable.gno
# golden: avl
prove -verify -vacuity $Z3FLAG docs/golden/avl/avl.gno
provemsg -verify -vacuity $Z3FLAG docs/golden/avl/broken_balance_norotate.gno 'fold acc(Mem(node))'
provemsg -verify -vacuity $Z3FLAG docs/golden/avl/broken_get_height.gno 'node.Node_height := wrapI8'
provemsg -verify -vacuity $Z3FLAG docs/golden/avl/broken_recursion.gno 'tmp0 := Node_Has(node, key)'
provemsg -verify -vacuity $Z3FLAG docs/golden/avl/broken_get_wrong_answer.gno 'ensures exists_g == old(inTree(node, key))'
provemsg -verify -vacuity $Z3FLAG docs/golden/avl/broken_get_writes_value.gno 'node.Node_value := null'
provemsg -verify -vacuity $Z3FLAG docs/golden/avl/broken_set_drop.gno 'fold acc(TreeMem(tree))'
provemsg -verify -vacuity $Z3FLAG docs/golden/avl/broken_set_wrong_side.gno 'assert strLt(key, minKey(node_l.Node_rightNode))'
recheck docs/golden/avl/certificate.json $Z3FLAG docs/golden/avl/avl.gno
# notproved_sizepanic.gno verifies by design (README: Not proved here)
# golden: crossrealm (docs/golden/crossrealm/README.md)
prove -verify -vacuity $Z3FLAG docs/golden/crossrealm/crossrealm.gno
provemsg -verify -vacuity $Z3FLAG docs/golden/crossrealm/broken_count_panic/crossrealm.gno '// nopanic: panic'
provemsg -verify -vacuity $Z3FLAG docs/golden/crossrealm/broken_deposit_panic/crossrealm.gno '// nopanic: panic'
acquire
recheck docs/golden/crossrealm/certificate.json $Z3FLAG docs/golden/crossrealm/crossrealm.gno
release
realms docs/golden/crossrealm
realms docs/golden/crossrealm/a_alone
realms docs/golden/crossrealm/broken_write Pay 'Assertion rlm(tmp4) == 1 might not hold.'
realms docs/golden/crossrealm/broken_invariant Deposit 'Assertion total >= 0 might not hold.'
realms docs/golden/crossrealm/broken_no_check Deposit 'Assertion total >= 0 might not hold.'
realms docs/golden/crossrealm/broken_other_caller Deposit 'Assertion total >= 0 might not hold.'
realms docs/golden/crossrealm/notproved_other_caller_in_pair_run Deposit 'Postcondition of Deposit might not hold. Assertion total >= 0 might not hold.'
# golden: caught (docs/golden/caught/README.md)
prove -verify -vacuity $Z3FLAG docs/golden/caught/caught.gno
provemsg -verify -vacuity -counterexample $Z3FLAG docs/golden/caught/broken_double_release.gno 'ensures globals().glob_deposits != null && globals().glob_held == sum(globals().glob_deposits)'
provemsg -verify -vacuity -counterexample $Z3FLAG docs/golden/caught/broken_refund_amount.gno 'ensures globals().glob_deposits != null && globals().glob_held == sum(globals().glob_deposits)'
provemsg -verify -vacuity -counterexample $Z3FLAG docs/golden/caught/broken_no_amount_check.gno 'tmp1 := avl_Tree_Set_g(globals().glob_deposits, id, boxN_int64(wrapI64((prev + amount))))'
provemsg -verify -vacuity -counterexample $Z3FLAG docs/golden/caught/broken_panic_deposit.gno '// nopanic: panic'
recheck docs/golden/caught/certificate.json -pkgpath gno.land/r/gnoprove/golden/caught $Z3FLAG docs/golden/caught/caught.gno
[ -n "$GOLDEN" ] && finish
echo "--- the rest of the prover gate:"
prove -verify -vacuity $Z3FLAG testdata/avl.gno
# avlcontents: the read path's answer on a concrete tree, and eight broken twins.
prove -verify -vacuity $Z3FLAG testdata/avlcontents.gno
prove -verify -vacuity $Z3FLAG testdata/avlcontents_witness.gno
provemsg -verify -vacuity $Z3FLAG testdata/avlcontents_wrong_answer.gno 'ensures exists_g == old(inTree(node, key))'
# The erase twins own the tree; erase_has is caught by the all-k value frame
# and erase_other by the noNil frame, whose nil it writes in an absent branch.
provemsg -verify -vacuity $Z3FLAG testdata/avlcontents_erase_other.gno 'ensures (node != null ==> noNil(node) == old(noNil(node)))'
provemsg -verify -vacuity $Z3FLAG testdata/avlcontents_erase_has.gno 'ensures (forall k: Seq[Int] :: {valueAt(node, k)} (valueAt(node, k) == old(valueAt(node, k))))'
provemsg -verify -vacuity $Z3FLAG testdata/avlcontents_descent_get.gno 'ensures exists_g == old(inTree(node, key))'
provemsg -verify -vacuity $Z3FLAG testdata/avlcontents_descent_has.gno 'ensures has == old(inTree(node, key))'
provemsg -verify -vacuity $Z3FLAG testdata/avlcontents_has_inner.gno 'ensures has == old(inTree(node, key))'
provemsg -verify -vacuity $Z3FLAG testdata/avlcontents_wrong_value.gno 'ensures (exists_g ==> (value == old(valueAt(node, key))))'
provemsg -verify -vacuity $Z3FLAG testdata/avlcontents_nil_value.gno 'ensures (!(exists_g) ==> value == null)'
prove -verify -vacuity $Z3FLAG testdata/avlcontents_ownerget.gno
prove -verify -vacuity $Z3FLAG testdata/avlcontents_absent.gno
# avlsorted: the unbounded order lemmas; the weak twin drops the left-key conjunct.
prove -verify -vacuity $Z3FLAG testdata/avlsorted.gno
provemsg -verify -vacuity $Z3FLAG testdata/avlsorted_weak.gno 'ensures (n != null && weakSorted(n)'
# avlwrite: the write helpers keep contents and values; the twins each break one clause.
prove -verify -vacuity $Z3FLAG testdata/avlwrite.gno
provemsg -verify -vacuity $Z3FLAG testdata/avlwrite_swap.gno 'assert (forall k: Seq[Int] :: {inTree(node.Node_leftNode, k)} inTree(node.Node_leftNode, k) == old(inTree(node.Node_leftNode, k)))'
provemsg -verify -vacuity $Z3FLAG testdata/avlwrite_lose.gno 'assert node_l.Node_size == S(l.Node_rightNode) + S(node_l.Node_rightNode)'
provemsg -verify -vacuity $Z3FLAG testdata/avlwrite_newnode.gno 'ensures (forall k: Seq[Int] :: {inTree(res0, k)} inTree(res0, k) == (k == key))'
provemsg -verify -vacuity $Z3FLAG testdata/avlwrite_false.gno 'assert false'
provemsg -verify -vacuity $Z3FLAG testdata/avlwrite_balance_drop.gno 'inTreeS(newSelf, k) == old(inTreeS(node, k))'
provemsg -verify -vacuity $Z3FLAG testdata/avlwrite_disorder.gno 'ensures sortedS(res0)'
# avlbal: the three balance twins; the first is what the gap clause prevents.
provemsg -verify -vacuity $Z3FLAG testdata/avlbal_false.gno 'assert false'
provemsg -verify -vacuity $Z3FLAG testdata/avlbal_norotate.gno 'fold acc(Mem(node))'
provemsg -verify -vacuity $Z3FLAG testdata/avlbal_wrongrot.gno 'Node_rotateLeft(node)'
# avlsize_wrap and avlheight_nosize drop the bound Set is owed;
# avlheight_norecurse skips the right child's recursive call in heightFitsNoRight;
# avlheight_nofits drops Set's heightFits call, so the HCap bound is unproved.
provemsg -verify -vacuity $Z3FLAG testdata/avlsize_wrap.gno 'ensures node.Node_size <= MaxSize()'
provemsg -verify -vacuity $Z3FLAG testdata/avlheight_nosize.gno 'Node_calcHeightAndSize(node_l)'
provemsg -verify -vacuity $Z3FLAG testdata/avlheight_norecurse.gno 'assert pow2(node.Node_height) <= node.Node_size'
provemsg -verify -vacuity $Z3FLAG testdata/avlheight_nofits.gno 'old[pre](H(node_l)) <= HCap()'
# avlset: Set keeps order, contents and values; each twin breaks one clause.
prove -verify -vacuity $Z3FLAG testdata/avlset.gno
provemsg -verify -vacuity $Z3FLAG testdata/avlset_false.gno 'assert false'
provemsg -verify -vacuity $Z3FLAG testdata/avlset_leafkey.gno 'ensures sorted(newSelf)'
provemsg -verify -vacuity $Z3FLAG testdata/avlset_equalleft.gno 'assert strLt(key, minKey(node_l.Node_rightNode))'
provemsg -verify -vacuity $Z3FLAG testdata/avlset_nil.gno 'valueAt(newSelf, k) == (k == key ? value : old[pre](valueAt(node_l, k)))'
provemsg -verify -vacuity $Z3FLAG testdata/avlset_min.gno 'minKey(node_l) == (strLt(key, old[pre](minKey(node)))'
# avltree: the Tree itself keeps order, contents and values end to end; the
# twins each break one clause, and Get leaves an owner able to Set.
prove -verify -vacuity $Z3FLAG testdata/avltree.gno
provemsg -verify -vacuity $Z3FLAG testdata/avltree_drop.gno 'treeInTree(tree, k) == (k == key'
provemsg -verify -vacuity $Z3FLAG testdata/avltree_false.gno 'assert false'
provemsg -verify -vacuity $Z3FLAG testdata/avltree_get_unsorted.gno ':= Node_Get(tree.Tree_node, key)'
provemsg -verify -vacuity $Z3FLAG testdata/avltree_witness_wrong.gno 'assert (typeOf(vb9) == -6 && typeOf(two) == -6'

# avlremove: Remove keeps order, contents, size, height and balance; the three
# twins each break one clause, and the pinned line is the assert closest to it.
provemsg -verify -vacuity $Z3FLAG testdata/avlremove_nokey.gno 'assert minKey(node_l.Node_rightNode) == node_l.Node_key'
provemsg -verify -vacuity $Z3FLAG testdata/avlremove_nobalance.gno 'fold acc(Mem(node_l))'
provemsg -verify -vacuity $Z3FLAG testdata/avlremove_newkey.gno 'newKey == Seq[Int]() ==> minKey(newNode)'
# ledgerpair: two distinct balances fit in sum(t), so Add64p cannot overflow;
# pair_same lets both keys be one, and the nopanic assert at Add64p fails.
prove -verify -vacuity $Z3FLAG testdata/ledgerpair/pair_ok.gno
provemsg -verify -vacuity $Z3FLAG testdata/ledgerpair/pair_same.gno 'assert npif_overflow_Add64p(toBal, amount)'
# The fixture's specs must be the corpus file's, line for line, for every
# function carrying // @ lines in both: receiver-less and any receiver alike.
specof() { awk -v n="$2" '
function fkey(l, recv, r, i, t) {
	sub(/^func[ \t]+/, "", l)
	if (l ~ /^\(/) {
		recv = l
		sub(/\).*$/, "", recv)
		sub(/^\(/, "", recv)
		i = split(recv, r, /[ \t]+/)
		t = r[i]
		sub(/^\*/, "", t)
		sub(/^\(/, "", t)
		sub(/\).*$/, "", t)
		sub(/^\([^)]*\)[ \t]*/, "", l)
	}
	sub(/[^A-Za-z0-9_].*$/, "", l)
	return (t == "" ? l : t "." l)
}
	/^func[ \t(]/ {
		matchbody = (fkey($0) == n)
		inb = 1
		if (matchbody) printf "%s", blk
		blk = ""
		next
	}
	inb && /^}/ { inb = 0; matchbody = 0; next }
	inb && matchbody { print; next }
	!inb && /^\/\// { blk = blk $0 "\n"; next }
	!inb { blk = "" }
' "$1" | grep '// @'; }
specfuncs() { awk '
function fkey(l, recv, r, i, t) {
	sub(/^func[ \t]+/, "", l)
	if (l ~ /^\(/) {
		recv = l
		sub(/\).*$/, "", recv)
		sub(/^\(/, "", recv)
		i = split(recv, r, /[ \t]+/)
		t = r[i]
		sub(/^\*/, "", t)
		sub(/^\(/, "", t)
		sub(/\).*$/, "", t)
		sub(/^\([^)]*\)[ \t]*/, "", l)
	}
	sub(/[^A-Za-z0-9_].*$/, "", l)
	return (t == "" ? l : t "." l)
}
	/^func[ \t(]/ {
		cur = fkey($0)
		inb = 1
		if (index(blk, "// @")) print cur
		blk = ""
		next
	}
	inb && /^}/ { inb = 0; next }
	inb { if (index($0, "// @")) print cur; next }
	/^\/\// { blk = blk $0 "\n"; next }
	{ blk = "" }
' "$1" | sort -u; }
# avltree.gno carries the whole read path, Tree.Set and Tree.Get included.
for fixture in testdata/avlcontents.gno testdata/avltree.gno; do
	specfuncs corpus/gno.land/p/nt/avl/v0/avl_read.gno > .specof.a
	specfuncs $fixture > .specof.b
	[ -s .specof.b ] || { bad "$fixture: no functions with // @ lines"; rm -f .specof.*; :; }
	for m in $(comm -12 .specof.a .specof.b); do
		specof corpus/gno.land/p/nt/avl/v0/avl_read.gno $m > .specof.ca
		specof $fixture $m > .specof.cb
		cmp -s .specof.ca .specof.cb ||
			{ bad "$fixture: $m specs differ from corpus avl_read.gno"; rm -f .specof.*; :; }
	done
done
rm -f .specof.a .specof.b .specof.ca .specof.cb
prove -verify -vacuity $Z3FLAG testdata/slices.gno
prove -verify -vacuity $Z3FLAG testdata/arrays.gno
prove -partial -verify -vacuity $Z3FLAG testdata/heaparray.gno
prove -verify -vacuity $Z3FLAG testdata/structvalues.gno
prove -verify -vacuity $Z3FLAG testdata/imported.gno
prove -verify -vacuity $Z3FLAG testdata/loops.gno
prove -verify -vacuity $Z3FLAG testdata/strings.gno
# strlemma: the three string-order lemmas are clause words; the two broken
# twins fail on the assert and on the precondition.
prove -verify -vacuity $Z3FLAG testdata/strlemma.gno
provemsg -verify -vacuity $Z3FLAG testdata/strlemma_nocite.gno 'assert strLt(a, c)'
provemsg -verify -vacuity $Z3FLAG testdata/strlemma_nocite.gno 'assert !(strLt(a, a))'
provemsg -verify -vacuity $Z3FLAG testdata/strlemma_pre.gno 'assert strLtTransF(a, b, c)'
prove -verify -vacuity $Z3FLAG testdata/dynamic.gno
prove -verify -vacuity $Z3FLAG testdata/outside_call.gno
prove -verify -vacuity $Z3FLAG testdata/address.gno
prove -verify -vacuity $Z3FLAG testdata/ghost.gno
prove -verify -vacuity $Z3FLAG testdata/pointers.gno
# nilboxname: distinct types whose nilBox names must never merge (unexported
# methods across packages, method signatures) and pairs Gno's TypeID makes one
# type (any/interface{}, an alias, variadic), false claims fail, true verify.
prove -verify -vacuity $Z3FLAG testdata/nilboxname.gno
prove -verify -vacuity $Z3FLAG testdata/reentrancy.gno
prove -verify -vacuity $Z3FLAG testdata/globals.gno
prove -verify -vacuity $Z3FLAG testdata/guarded.gno
prove -partial -verify -vacuity $Z3FLAG testdata/refcopy.gno
prove -partial -verify -vacuity $Z3FLAG testdata/agree.gno
prove -partial -verify -vacuity $Z3FLAG testdata/closure.gno
prove -partial -verify -vacuity $Z3FLAG testdata/callback.gno
prove -partial -verify -vacuity $Z3FLAG testdata/append.gno
prove -partial -verify -vacuity $Z3FLAG testdata/branch.gno
prove -partial -verify -vacuity $Z3FLAG testdata/builtins.gno
prove -partial -verify -vacuity $Z3FLAG testdata/basics.gno
prove -partial -verify -vacuity $Z3FLAG testdata/fieldaddr.gno
prove -partial -verify -vacuity $Z3FLAG testdata/literals.gno
prove -partial -verify -vacuity $Z3FLAG testdata/maps.gno
# A float need not equal itself (NaN), so sameAsItself is a pinned red.
provemsg -verify -vacuity $Z3FLAG testdata/floats.gno 'ensures acc(p.P_w) && res0'
echo "--- fltrt (T291): the int/float round trip is the identity only up to 2^53"
provemsg -verify -vacuity $Z3FLAG testdata/fltrt/unguarded.gno '// nopanic: panic'
prove -verify -vacuity $Z3FLAG testdata/fltrt/guarded.gno
prove -verify -vacuity $Z3FLAG testdata/fltrt/normal_unguarded.gno
prove -verify -vacuity $Z3FLAG testdata/fltrt/normal_guarded.gno
prove -verify -vacuity $Z3FLAG testdata/runes.gno
prove -partial -verify -vacuity $Z3FLAG testdata/defer.gno
prove -verify -vacuity $Z3FLAG testdata/fallthrough.gno
prove -partial -verify -vacuity $Z3FLAG testdata/labels.gno
# foreignwrite: a contract-less foreign call writes through its pointer arg, so
# the false "still zero" claims must fail (run.want pins the exact methods).
prove -verify -vacuity $Z3FLAG testdata/foreignwrite.gno
# foreignhavoc4: seven alias shapes a contract-less foreign call writes through;
# the false "still zero" claims must fail (run.want pins the exact methods).
prove -verify -vacuity $Z3FLAG testdata/foreignhavoc4.gno
# foreignhavoc2: the same shapes plus three call paths (discard, multi-value,
# return); all eight false claims must fail.
prove -verify -vacuity $Z3FLAG testdata/foreignhavoc2.gno
# foreignhavoc3: the ten true programs the fix must still prove.
prove -verify -vacuity $Z3FLAG testdata/foreignhavoc3.gno
# refusedentry: a refused exported function can still re-enter; the false
# "still zero" claims after an interface call must fail (run.want).
prove -partial -verify -vacuity $Z3FLAG testdata/refusedentry.gno
prove -partial -verify -vacuity $Z3FLAG testdata/refusedentry2.gno
# fnarg1-6: a function value handed to a contract-less call (T225 witnesses);
# every false claim must fail (run.want, oracle/FNARG).
prove -verify -vacuity $Z3FLAG testdata/fnarg1.gno
prove -verify -vacuity $Z3FLAG testdata/fnarg2.gno
prove -verify -vacuity $Z3FLAG testdata/fnarg3.gno
refuses testdata/fnarg4.gno 'with no static target'
prove -verify -vacuity $Z3FLAG testdata/fnarg5/a.gno
prove -verify -vacuity $Z3FLAG testdata/fnarg6.gno
prove -partial -verify -vacuity $Z3FLAG testdata/fnarg7.gno
# nest1-2: a function in a struct field, slice, map value or receiver's fields
# (T211 C45 witnesses); every false claim must fail (run.want).
prove -partial -verify -vacuity $Z3FLAG testdata/nest1.gno
prove -partial -verify -vacuity $Z3FLAG testdata/nest2.gno
# sibl: a same-package sibling-file call writes through its pointer arg; the
# false "still zero" claim must fail (run.want pins the exact method).
prove -verify -vacuity $Z3FLAG testdata/sibl/a.gno
# rangemapsel: the loop permission is emitted only when its trigger base is a
# simple path; a map read, a nested aloc (slice-element subject) or an inlined
# literal drops it, while a hoisted make/slice/map/pointer or named-slice
# literal keeps it, so each function keeps its own verdict (T218).
prove -partial -verify -vacuity $Z3FLAG testdata/rangemapsel.gno
# cyc*: an own self-referring type is forgotten type-wide (T246), so its false
# claim fails; a sibling-file call still refuses.

# nopanicmsg <file> <text>: the NOPANIC line must hold <text> (N7).
nopanicmsg() {
	out=$(./gnoprove "$1" 2>&1 || true)
	printf '%s\n' "$out" | grep -F -- 'NOPANIC' | grep -F -- "$2" > /dev/null ||
		{ bad "$1: no NOPANIC line holding [$2]"; return 0; }
	echo "run.sh: $1: NOPANIC line holds: $2"
}

# nopanicfailed <file>: after verification the NOPANIC line must be absent
# when the file's only nopanic function failed (M1).
nopanicfailed() {
	mine || return 0
	out=$(./gnoprove -verify -vacuity $Z3FLAG "$1" 2>&1 || true)
	printf '%s\n' "$out" | grep -F -- 'NOPANIC' > /dev/null &&
		{ bad "$1: NOPANIC line lists a function that failed"; return 0; }
	echo "run.sh: $1: no NOPANIC line (its only nopanic function failed)"
}

# nopanicfailedp <file>: with -partial, a proved caller is not listed when a
# nopanic callee was refused (N8).
nopanicfailedp() {
	mine || return 0
	out=$(./gnoprove -partial -verify -vacuity $Z3FLAG "$1" 2>&1 || true)
	printf '%s\n' "$out" | grep -F -- 'NOPANIC' > /dev/null &&
		{ bad "$1: NOPANIC line lists a function whose nopanic callee was refused"; return 0; }
	echo "run.sh: $1: no NOPANIC line (a nopanic callee was refused)"
}

# nopaniccert <file>: certificate.json records the nopanic functions (M2).
nopaniccert() {
	if [ "${LOCAL:-}" = 1 ]; then echo "run.sh: $1: certificate not checked (LOCAL=1)"; return 0; fi
	tmp=$(mktemp -d)
	./gnoprove -cert "$tmp/cert.json" $Z3FLAG "$1" > /dev/null 2>&1 || true
	grep -q '"nopanic"' "$tmp/cert.json" 2>/dev/null ||
		{ bad "$1: certificate has no nopanic list"; rm -rf "$tmp"; return 0; }
	echo "run.sh: $1: certificate lists its nopanic functions"
	rm -rf "$tmp"
}
prove -partial -verify -vacuity $Z3FLAG testdata/cyc4.gno
# T246: an own self-referring type now translates and its false claim fails;
# the sibling-file fixtures (cycsib_*) translate too, and their false claim fails.
for f in testdata/cyc1.gno testdata/cyc2.gno testdata/cyc3.gno testdata/cyc9.gno testdata/cyc10.gno; do prove -partial -verify -vacuity $Z3FLAG "$f"; done
# So does a library's (FP-250).
for f in testdata/cyc5.gno testdata/cyc6.gno testdata/cyc7.gno testdata/cyc8.gno; do prove -partial -verify -vacuity $Z3FLAG "$f"; done
for f in testdata/cycsib_s/a.gno testdata/cycsib_m/a.gno testdata/cycsib_ab/a.gno; do prove -partial -verify -vacuity $Z3FLAG "$f"; done
# fnv1-5: the T208 challenger's function-value shapes (A33); 1, 2, 4, 5 must fail
# (run.want), 3 and 4 refuse (the run body is not translated).
prove -verify -vacuity $Z3FLAG testdata/fnv1.gno
prove -verify -vacuity $Z3FLAG testdata/fnv2.gno
refuses testdata/fnv3.gno 'whose reach the model cannot bound'
prove -partial -verify -vacuity $Z3FLAG testdata/fnv4.gno
prove -verify -vacuity $Z3FLAG testdata/fnv5.gno
# att_*, sibl2, foreignhavoc5-10: alias shapes behind contract-less foreign or
# sibling calls (T211); the false claims must fail (run.want), att_iface refuses.
refuses testdata/att_iface.gno 'with no static target'
refuses testdata/att_arr1.gno 'whose reach the model cannot bound'
prove -verify -vacuity $Z3FLAG testdata/att_name.gno
prove -verify -vacuity $Z3FLAG testdata/att_var1.gno
prove -verify -vacuity $Z3FLAG testdata/sibl2/a.gno
prove -verify -vacuity $Z3FLAG testdata/foreignhavoc5.gno
prove -verify -vacuity $Z3FLAG testdata/foreignhavoc6.gno
prove -verify -vacuity $Z3FLAG testdata/foreignhavoc7.gno
prove -verify -vacuity $Z3FLAG testdata/foreignhavoc8.gno
prove -verify -vacuity $Z3FLAG testdata/foreignhavoc9.gno
prove -verify -vacuity $Z3FLAG testdata/foreignhavoc10.gno
prove -verify -vacuity $Z3FLAG testdata/h01.gno
prove -verify -vacuity $Z3FLAG testdata/order1.gno
# T232: the evaluation-order witnesses; every Bad claim must fail, every Ok prove.
prove -partial -verify -vacuity $Z3FLAG testdata/order2.gno
# T241: the second evaluation-order set; every false claim fails, every Ok proves.
prove -partial -verify -vacuity $Z3FLAG testdata/order3.gno
prove -partial -verify -vacuity $Z3FLAG testdata/order4.gno
prove -partial -verify -vacuity $Z3FLAG testdata/order5.gno
# T241 lesser: a map entry multi-assign and a foreign field's address refuse.
refuses testdata/fault-swapmap.gno 'a simultaneous assignment to a map entry is unsupported'
refuses testdata/fault-fieldaddr.gno 'taking the address of a field of a foreign struct is unsupported'
# T243: a line directive in a sibling file moves that code onto this file's positions.
refuses testdata/fault-linedir-sib/a.gno 'a line directive'
refuses testdata/fault-linedir-sib2/a.gno 'a line directive'
# T242: a whole-array assignment over a shared array refuses; the local-only form proves.
refuses testdata/fault-arrayassign.gno 'the Gno VM gives the variable a new array'
prove -verify -vacuity $Z3FLAG testdata/arrayassignok.gno
# T250: chain.Emit has a clause-less contract that changes nothing; a fact
# that survives it verifies, one that crosses an opaque call still fails.
prove -verify -vacuity $Z3FLAG testdata/opq/emit1.gno
prove -partial -verify -vacuity $Z3FLAG testdata/opq/emit2.gno
# F3: a caller holding arr/off/len but not cap boxes a slice into an opaque
# call and reads an element; the direct unguarded forget must fail on the
# unheld cap, so `res0 == 7` is not verified (fails closed, VM answer is 5).
provemsg -verify -vacuity $Z3FLAG testdata/f3witness.gno 'a call through an interface can re-enter and change this'
# A body fitted to a contract owes the invariant its caller assumes back.
prove -verify -vacuity $Z3FLAG testdata/escfitwrite.gno
provemsg -verify -vacuity $Z3FLAG testdata/escfitbreak.gno 'ensures globals().glob_hits >= 0'
provemsg -verify -vacuity $Z3FLAG testdata/fitframe.gno 'ensures globals().glob_hits == old(globals().glob_hits)'
provemsg -verify -vacuity $Z3FLAG testdata/fitrunbreak.gno 'ensures globals().glob_hits >= 0'
# T246: an own self-referring type is forgotten type-wide; the deep write fails.
prove -verify -vacuity $Z3FLAG testdata/opq/sr_list.gno
prove -verify -vacuity $Z3FLAG testdata/opq/sr_tree.gno
prove -verify -vacuity $Z3FLAG testdata/opq/sr_slice.gno
prove -verify -vacuity $Z3FLAG testdata/opq/sr_map.gno
prove -verify -vacuity $Z3FLAG testdata/opq/sr_iface.gno
prove -verify -vacuity $Z3FLAG testdata/opq/sr_mutual.gno
prove -verify -vacuity $Z3FLAG testdata/opq/sr_boxed.gno
prove -verify -vacuity $Z3FLAG testdata/opq/sr_private.gno
prove -verify -vacuity $Z3FLAG testdata/opq/sr_ok.gno
# T228: the opaque-call witnesses (oracle/OPAQUE); every claim must fail.
prove -partial -verify -vacuity $Z3FLAG testdata/opq/a01.gno
prove -partial -verify -vacuity $Z3FLAG testdata/opq/a03.gno
prove -partial -verify -vacuity $Z3FLAG testdata/opq/a04.gno
refuses testdata/opq/a05.gno 'with no static target'
prove -partial -verify -vacuity $Z3FLAG testdata/opq/b01.gno
prove -partial -verify -vacuity $Z3FLAG testdata/opq/b06.gno
refuses testdata/opq/d01.gno 'with no static target'
prove -partial -verify -vacuity $Z3FLAG testdata/opq/d02.gno
# T229: interface method calls and deferred calls are opaque too.
prove -partial -verify -vacuity $Z3FLAG testdata/opq/d03.gno
prove -partial -verify -vacuity $Z3FLAG testdata/opq/d04.gno
# T223: an interface-typed value is forgotten through every implementer.
prove -partial -verify -vacuity $Z3FLAG testdata/opq/iface1.gno
prove -partial -verify -vacuity $Z3FLAG testdata/opq/iface2.gno
refuses testdata/opq/iface3.gno 'with no static target'
prove -partial -verify -vacuity $Z3FLAG testdata/opq/iface4.gno
prove -partial -verify -vacuity $Z3FLAG testdata/opq/iface5.gno
prove -partial -verify -vacuity $Z3FLAG testdata/opq/iface6.gno
# T223: a latch keeps nothing through an opaque call; these false claims fail.
prove -partial -verify -vacuity $Z3FLAG testdata/opq/latch4.gno
prove -partial -verify -vacuity $Z3FLAG testdata/opq/latch5.gno
refuses testdata/opq/latch6.gno '`noreentry busy` is not upheld: the function literal at latch6.gno:19'
refuses testdata/opq/latch9.gno 'Credit requires !busy, and it is used as a value, where no call checks that'
refuses testdata/opq/latchpre.gno '(*Ctr).Set requires !busy, and i.Set may run it, where no call checks that'
refuses testdata/opq/latchsib3/a.gno '`noreentry busy` is not upheld: a file not checked in this run (b.gno)'
refuses testdata/opq/latchsib5/a.gno '`noreentry busy` is not upheld: a file not checked in this run (b.gno)'
refuses testdata/opq/latchsib10/a.gno '`noreentry busy` is not upheld: a file not checked in this run (b.gno)'
refuses testdata/opq/anyu1.gno 'with no static target'
refuses testdata/opq/e02.gno 'with no static target'
# T222: forget-term binder names are fresh at construction; keyref proves, and
# the false cap_* claims fail on the claim, never on a whole-file type error.
prove -partial -verify -vacuity $Z3FLAG testdata/opq/keyref.gno
prove -partial -verify -vacuity $Z3FLAG testdata/opq/cap_k.gno
prove -partial -verify -vacuity $Z3FLAG testdata/opq/cap_q.gno
prove -partial -verify -vacuity $Z3FLAG testdata/opq/cap_r.gno
# T222 fix2: two distinct captured globals of one shape: both forgets emit.
prove -partial -verify -vacuity $Z3FLAG testdata/opq/c5.gno
# T248: two forget groups of one shape are both emitted; the false claims fail.
prove -partial -verify -vacuity $Z3FLAG testdata/opq/tp_sub.gno
prove -partial -verify -vacuity $Z3FLAG testdata/opq/tp_heap.gno
prove -partial -verify -vacuity $Z3FLAG testdata/opq/tp_two.gno
prove -partial -verify -vacuity $Z3FLAG testdata/opq/tp_one.gno
prove -partial -verify -vacuity $Z3FLAG testdata/opq/tp_ok.gno
refuses testdata/opq/tp_loop.gno 'an opaque call inside a loop with a quantified invariant'
refuses testdata/opq/tp_range.gno 'an opaque call inside a loop with a quantified invariant'
# T222 r5: the binder fixtures now translate, and a sliced global saved into an
# argument before Swap() keeps its own forget term (A90).
# bind_q's Call fails: the forget drops g1's header, and nothing gives the
# realm invariant back after the call (precision, not soundness).
prove -partial -verify -vacuity $Z3FLAG testdata/opq/bind_q.gno
prove -partial -verify -vacuity $Z3FLAG testdata/opq/bind_hq0.gno
prove -partial -verify -vacuity $Z3FLAG testdata/opq/bind_hk0.gno
prove -partial -verify -vacuity $Z3FLAG testdata/opq/identg.gno
prove -partial -verify -vacuity $Z3FLAG testdata/opq/merge_swap.gno
# T222 r6: the field, element, dereference and re-slice operands read before a
# later call each keep their own forget term (A99).
prove -partial -verify -vacuity $Z3FLAG testdata/opq/merge_field.gno
prove -partial -verify -vacuity $Z3FLAG testdata/opq/f09.gno
prove -partial -verify -vacuity $Z3FLAG testdata/opq/p7.gno
prove -partial -verify -vacuity $Z3FLAG testdata/opq/r06.gno
# T230: calls to a refused function are opaque, and its package state is forgotten.
prove -partial -verify -vacuity $Z3FLAG testdata/opq/r07.gno
refuses testdata/opq/r07.gno 'recover() is unsupported'
prove -partial -verify -vacuity $Z3FLAG testdata/opq/r08.gno
refuses testdata/opq/r08.gno 'recover() is unsupported'
prove -partial -verify -vacuity $Z3FLAG testdata/opq/r10.gno
refuses testdata/opq/r10.gno 'recover() is unsupported'
prove -partial -verify -vacuity $Z3FLAG testdata/opq/p11.gno
prove -partial -verify -vacuity $Z3FLAG testdata/opq/paramother.gno
prove -partial -verify -vacuity $Z3FLAG testdata/opq/paramother_frac.gno
prove -partial -verify -vacuity $Z3FLAG testdata/opq/paramother_cond.gno
prove -partial -verify -vacuity $Z3FLAG testdata/opq/paramother_prec.gno
prove -partial -verify -vacuity $Z3FLAG testdata/opq/w5_selfnamed.gno
prove -partial -verify -vacuity $Z3FLAG testdata/opq/w10_realloc.gno
# T221 fix4: operators inside string literals bind nothing.
prove -partial -verify -vacuity $Z3FLAG testdata/opq/paramother_str.gno
prove -partial -verify -vacuity $Z3FLAG testdata/opq/paramother_strq.gno
# T221 fix5: rune literals and raw strings are quoted text too.
prove -partial -verify -vacuity $Z3FLAG testdata/opq/paramother_rune.gno
prove -partial -verify -vacuity $Z3FLAG testdata/opq/paramother_raw.gno
prove -partial -verify -vacuity $Z3FLAG testdata/opq/paramother_runcond.gno
# T221 fix6: block and line comments are not code.
prove -partial -verify -vacuity $Z3FLAG testdata/opq/paramother_comblock.gno
prove -partial -verify -vacuity $Z3FLAG testdata/opq/paramother_comline.gno
prove -partial -verify -vacuity $Z3FLAG testdata/opq/paramother_commcond.gno
prove -partial -verify -vacuity $Z3FLAG testdata/opq/f01.gno
prove -partial -verify -vacuity $Z3FLAG testdata/opq/n1o.gno
prove -partial -verify -vacuity $Z3FLAG testdata/opq/o3.gno
prove -partial -verify -vacuity $Z3FLAG testdata/opq/p1.gno
prove -partial -verify -vacuity $Z3FLAG testdata/opq/p2.gno
prove -partial -verify -vacuity $Z3FLAG testdata/opq/p3.gno
prove -partial -verify -vacuity $Z3FLAG testdata/opq/p4.gno
prove -partial -verify -vacuity $Z3FLAG testdata/opq/p5.gno
prove -partial -verify -vacuity $Z3FLAG testdata/opq/p6.gno
prove -partial -verify -vacuity $Z3FLAG testdata/opq/p7b.gno
prove -partial -verify -vacuity $Z3FLAG testdata/opq/p7c.gno
prove -partial -verify -vacuity $Z3FLAG testdata/opq/s02/a.gno
prove -partial -verify -vacuity $Z3FLAG testdata/opq/tmp1.gno
prove -partial -verify -vacuity $Z3FLAG testdata/opq/walias.gno
# T237: an opaque call also forgets what is folded inside a predicate.
prove -partial -verify -vacuity $Z3FLAG testdata/opq/pred1.gno
prove -partial -verify -vacuity $Z3FLAG testdata/opq/pred2.gno
prove -partial -verify -vacuity $Z3FLAG testdata/opq/pred3.gno
prove -partial -verify -vacuity $Z3FLAG testdata/opq/pred4.gno
prove -partial -verify -vacuity $Z3FLAG testdata/opq/pred5.gno
prove -verify -vacuity $Z3FLAG testdata/opq/predok.gno
# T235: a sealed foreign type stops the reach walk instead of being refused.
prove -partial -verify -vacuity $Z3FLAG testdata/opq/seal1.gno
prove -partial -verify -vacuity $Z3FLAG testdata/opq/seal2.gno
prove -partial -verify -vacuity $Z3FLAG testdata/opq/seal3.gno
prove -partial -verify -vacuity $Z3FLAG testdata/opq/seal4.gno
prove -partial -verify -vacuity $Z3FLAG testdata/opq/seal5.gno
prove -partial -verify -vacuity $Z3FLAG testdata/opq/seal6.gno
prove -partial -verify -vacuity $Z3FLAG testdata/opq/seal7.gno
prove -verify -vacuity $Z3FLAG testdata/opq/sealok.gno
# T245: a temporary whose Go type is recorded elsewhere is forgotten.
prove -partial -verify -vacuity $Z3FLAG testdata/opq/tmpty1.gno
prove -partial -verify -vacuity $Z3FLAG testdata/opq/tmpty2.gno
prove -partial -verify -vacuity $Z3FLAG testdata/opq/tmpty3.gno
prove -partial -verify -vacuity $Z3FLAG testdata/opq/tmpty4.gno
prove -partial -verify -vacuity $Z3FLAG testdata/opq/tmpty5.gno
prove -verify -vacuity $Z3FLAG testdata/opq/tmptyok.gno
# T249 r3: a backward goto makes a loop the defer count cannot follow.
refuses testdata/opq/defergoto1.gno 'a defer inside a loop is unsupported'
# T235 round 2: embedded fields, mangled-name collisions, raw predicates, loops.
# T290: a call is resolved through its go/types object, so two Go objects that
# mangle to one Viper name are refused rather than guessed at.
refuses testdata/namecoll/namecoll_plain.gno 'name collision: method (T).Get and variable T_Get both map to T_Get'
refuses testdata/namecoll/ifacecoll_plain.gno 'name collision: interface method (I).Get and function I_Get both map to I_Get'
refuses testdata/namecoll/errorcoll_plain.gno 'name collision: interface method (error).Error and function error_Error both map to error_Error'
refuses testdata/namecoll/namedfn_plain.gno 'name collision: method (T).Get and variable T_Get both map to T_Get'
# T290 A139/A140: the scanned name is the emitter's, from the method's
# declaring type and package, so embedded and imported interfaces agree.
refuses testdata/namecoll/embederr_plain.gno 'name collision: interface method (error).Error and function error_Error both map to error_Error'
refuses testdata/namecoll/importcoll_plain.gno 'name collision: interface method (lib.Poker).Poke and function lib_Poker_Poke both map to lib_Poker_Poke'
prove -verify -vacuity $Z3FLAG testdata/namecoll/importok_plain.gno
prove -partial -verify -vacuity $Z3FLAG testdata/opq/sealemb1.gno
prove -partial -verify -vacuity $Z3FLAG testdata/opq/sealemb2.gno
# T222 r4+: mname1-3 name distinct Viper methods now, so they translate; the
# false "res0 == 0" claim fails on the claim, not on a name collision.
prove -partial -verify -vacuity $Z3FLAG testdata/opq/mname1.gno
prove -partial -verify -vacuity $Z3FLAG testdata/opq/mname2.gno
prove -partial -verify -vacuity $Z3FLAG testdata/opq/mname3.gno
prove -partial -verify -vacuity $Z3FLAG testdata/opq/predraw.gno
prove -partial -verify -vacuity $Z3FLAG testdata/opq/loop1.gno
prove -partial -verify -vacuity $Z3FLAG testdata/opq/loop2.gno
prove -verify -vacuity $Z3FLAG testdata/opq/bound1.gno
prove -verify -vacuity $Z3FLAG testdata/opq/loopok.gno
# T239: a return inside an opaque loop, a magic wand, two predicates on one line.
prove -partial -verify -vacuity $Z3FLAG testdata/opq/loopret1.gno
prove -partial -verify -vacuity $Z3FLAG testdata/opq/loopret2.gno
refuses testdata/opq/wand1.gno 'magic wands (--*, package, apply) are unsupported'
prove -partial -verify -vacuity $Z3FLAG testdata/opq/predtwo.gno
prove -verify -vacuity $Z3FLAG testdata/opq/loopretok.gno
# T249: a deferred opaque call in a literal forgets what the result reaches.
prove -partial -verify -vacuity $Z3FLAG testdata/opq/deferlit1.gno
prove -verify -vacuity $Z3FLAG testdata/opq/deferlitok.gno
# T249 round 2: a deferred body runs only where its defer statement ran.
prove -partial -verify -vacuity $Z3FLAG testdata/opq/defercond1.gno
prove -partial -verify -vacuity $Z3FLAG testdata/opq/defercond2.gno
refuses testdata/opq/defercond2.gno 'a defer inside a loop is unsupported'
refuses testdata/opq/defernest1.gno 'a defer inside a deferred function literal is unsupported'
refuses testdata/opq/defernest2.gno 'a defer inside a deferred function literal is unsupported'
# T253: a quantified forget takes only the permission the function holds.
prove -partial -verify -vacuity $Z3FLAG testdata/opq/q253ok.gno
prove -partial -verify -vacuity $Z3FLAG testdata/opq/q253bad.gno
prove -partial -verify -vacuity $Z3FLAG testdata/opq/q253cap.gno
refuses testdata/opq/q253half.gno 'relative index and an explicit amount: this is unsupported'
refuses testdata/opq/q254inv.gno 'inside a loop with a quantified invariant: this is unsupported'
refuses testdata/opq/q254invparen.gno 'inside a loop with a quantified invariant: this is unsupported'
refuses testdata/opq/q254invparenterm.gno 'inside a loop with a quantified invariant: this is unsupported'
refuses testdata/opq/q254invcond.gno 'inside a loop with a quantified invariant: this is unsupported'
refuses testdata/opq/q254invparen2.gno 'inside a loop with a quantified invariant: this is unsupported'
refuses testdata/opq/q254range.gno 'inside a loop with a quantified invariant: this is unsupported'
refuses testdata/opq/q254invacc.gno 'inside a loop with a quantified invariant: this is unsupported'
refuses testdata/opq/q254bare.gno 'inside a loop with a quantified invariant: this is unsupported'
refuses testdata/opq/q254rangeinv.gno 'inside a loop with a quantified invariant: this is unsupported'
refuses testdata/opq/q254map.gno 'inside a loop with a quantified invariant: this is unsupported'
refuses testdata/opq/q254split.gno 'inside a loop with a quantified invariant: this is unsupported'
refuses testdata/opq/q254splitrange.gno 'inside a loop with a quantified invariant: this is unsupported'
refuses testdata/opq/q254splitmap.gno 'inside a loop with a quantified invariant: this is unsupported'
refuses testdata/opq/q254splitacc.gno 'inside a loop with a quantified invariant: this is unsupported'
refuses testdata/opq/q254splitaccrange.gno 'inside a loop with a quantified invariant: this is unsupported'
refuses testdata/opq/q254splitaccmap.gno 'inside a loop with a quantified invariant: this is unsupported'
refuses testdata/opq/q254global.gno 'inside a loop with a quantified invariant: this is unsupported'
refuses testdata/opq/q254alocsp.gno 'inside a loop with a quantified invariant: this is unsupported'
refuses testdata/opq/q254elemsp.gno 'inside a loop with a quantified invariant: this is unsupported'
refuses testdata/opq/q254reqonly.gno 'inside a loop with a quantified invariant: this is unsupported'
prove -partial -verify -vacuity $Z3FLAG testdata/opq/q254ok.gno
prove -partial -verify -vacuity $Z3FLAG testdata/opq/q254loopok.gno
# T254 fix6: the loop-depth rule refuses this quantified forget inside a loop,
# even though no quantified permission is in scope. A lost proof, not a crash.
refuses testdata/opq/q253loop.gno 'inside a loop with a quantified invariant: this is unsupported'
# T256: the exit rebuild of a deferred opaque forget covers locals declared after it.
prove -partial -verify -vacuity $Z3FLAG testdata/opq/dfr1.gno
# T256: a contract-less sibling call that re-enters is not given the invariant back.
refuses testdata/opq/sib1/a.gno 'because b.gno may break it'
# T256: C, called by B, reaches an opaque call, so B cannot keep its promise about g.X.
prove -partial -verify -vacuity $Z3FLAG testdata/opq/fpr1.gno
echo "--- real upstream code, verbatim:"
prove -partial -verify -vacuity $Z3FLAG corpus/gno.land/p/nt/avl/v0/avl_iterate.gno
prove -partial -verify -vacuity $Z3FLAG corpus/gno.land/p/nt/seqid/v0/seqid.gno
prove -partial -verify -vacuity $Z3FLAG corpus/gno.land/p/nt/ownable/v0/ownable_excerpt.gno
prove -partial -verify -vacuity $Z3FLAG corpus/gno.land/p/nt/combinederr/v0/combinederr.gno
prove -partial -verify -vacuity $Z3FLAG corpus/gno.land/p/moul/once/v0/once.gno
prove -partial -verify -vacuity $Z3FLAG corpus/gno.land/p/nt/addrset/v0/addrset.gno
prove -partial -verify -vacuity $Z3FLAG corpus/gno.land/p/nt/avl/v0/avl_read.gno
prove -partial -verify -vacuity $Z3FLAG corpus/gno.land/p/onbloc/uint256/v0/uint256_cmp.gno
prove -partial -verify -vacuity $Z3FLAG corpus/gno.land/p/nt/grc20/v0/ledger.gno
prove -partial -verify -vacuity $Z3FLAG corpus/gno.land/p/nt/grc20/v0/token.gno
prove -partial -verify -vacuity $Z3FLAG corpus/gno.land/p/nt/grc721/v0/ledger.gno
prove -partial -verify -vacuity $Z3FLAG corpus/gno.land/p/nt/grc721/v0/token.gno
prove -partial -verify -vacuity $Z3FLAG corpus/gno.land/p/nt/grc721/v0/tellers.gno
echo "--- a second package, proved from the shipped specification library:"
prove -verify -vacuity $Z3FLAG examples/checkpoint_votes.gno
echo "--- nopanic (T287c): rows 1, 5, 6 and 8 assert; the rest refuse"
provemsg -verify -vacuity $Z3FLAG testdata/nopanic/div-param.gno '// nopanic: division'
prove -verify -vacuity $Z3FLAG testdata/nopanic/div-requires.gno
prove -verify -vacuity $Z3FLAG testdata/nopanic/div-and.gno
prove -safety -verify -vacuity $Z3FLAG testdata/nopanic/div-and.gno
provemsg -verify -vacuity $Z3FLAG testdata/nopanic/div-or.gno '// nopanic: division'
provemsg -verify -vacuity $Z3FLAG testdata/nopanic/panic-reachable.gno '// nopanic: panic'
prove -verify -vacuity $Z3FLAG testdata/nopanic/panic-guarded.gno
provemsg -verify -vacuity $Z3FLAG testdata/nopanic/panic-always.gno '// nopanic: panic'
provemsg -verify -vacuity $Z3FLAG testdata/nopanic/nil-field.gno '// nopanic: nil'
prove -verify -vacuity $Z3FLAG testdata/nopanic/nil-guarded.gno
prove -verify -vacuity $Z3FLAG testdata/nopanic/nil-and.gno
provemsg -verify -vacuity $Z3FLAG testdata/nopanic/nil-or.gno '// nopanic: nil'
provemsg -verify -vacuity $Z3FLAG testdata/nopanic/nil-star.gno '// nopanic: nil'
provemsg -verify -vacuity $Z3FLAG testdata/nopanic/nil-held.gno '// nopanic: nil'
prove -verify -vacuity $Z3FLAG testdata/nopanic/nil-pointercall.gno
provemsg -verify -vacuity $Z3FLAG testdata/nopanic/foreignwrite-p.gno '// nopanic: realm write'
provemsg -verify -vacuity $Z3FLAG testdata/nopanic/row8-assert.gno 'assert typeOf'
prove -verify -vacuity $Z3FLAG testdata/nopanic/term-range.gno
refuses testdata/nopanic/foreignwrite-refused.gno 'write through a pointer with no realm check'
refuses testdata/nopanic/call-non-nopanic.gno 'which is not nopanic'
provemsg -verify -vacuity $Z3FLAG testdata/nopanic/call-stub.gno '// nopanic: callee condition'
refuses testdata/nopanic/call-funcvalue.gno 'which is not nopanic'
refuses testdata/nopanic/call-iface.gno 'which is not nopanic'
refuses testdata/nopanic/term-recursion.gno 'decreases clause on recursion'
refuses testdata/nopanic/term-loop.gno 'decreases clause on loop'
refuses testdata/nopanic/term-underscore.gno 'decreases _'
refuses testdata/nopanic/assume.gno 'nopanic: assume'
refuses testdata/nopanic/row2-index.gno 'nopanic: index'
refuses testdata/nopanic/row2-write.gno 'nopanic: index'
refuses testdata/nopanic/row3-slice.gno 'nopanic: slice'
refuses testdata/nopanic/row2-arrayptr.gno 'nopanic: array pointer'
refuses testdata/nopanic/row7-map.gno 'nopanic: nil map write'
refuses testdata/nopanic/row12-conversion.gno 'nopanic: conversion'
refuses testdata/nopanic/row13-banker.gno 'which is not nopanic'
refuses testdata/nopanic/row18-make.gno 'nopanic: make'
refuses testdata/nopanic/row18-shift.gno 'nopanic: shift'
refuses testdata/nopanic/row19-iface-eq.gno 'nopanic: interface comparison'
refuses testdata/nopanic/defer.gno 'defer in a nopanic function'
# T287c revision 1: generated grants hold only where the pointer is (F1),
# row 19 covers switch tags and map keys, and a raw call is no assumption.
provemsg -verify -vacuity $Z3FLAG testdata/nopanic/nil-calleegrant.gno '// nopanic: nil'
refuses testdata/nopanic/row19-iface-switch.gno 'nopanic: interface switch tag'
refuses testdata/nopanic/row19-ifacemap.gno 'a map with an interface key that may hold a float'
refuses testdata/nopanic/raw-bodiless.gno 'nopanic: raw call to G'
refuses testdata/nopanic/raw-bodied.gno 'nopanic: Viper declarations in a file with nopanic functions are unsupported'
nopanicmsg testdata/nopanic/nil-star.gno 'generated requires: requires p != null ==> acc(p.ptr_Int)'
nopanicmsg testdata/nopanic/div-requires.gno 'F (no generated requires)'
# rev2 (U1-U3, T1, R1, minor): the held receiver in an object model, assume
# anywhere in ghost text, composite interface types, a backward goto, raw
# keywords, println and the NOPANIC line after verification.
provemsg -verify -vacuity $Z3FLAG testdata/nopanic/nil-heldobj.gno '// nopanic: nil'
refuses testdata/nopanic/ghost-assume.gno 'nopanic: assume'
refuses testdata/nopanic/assume-tab.gno 'nopanic: assume'
refuses testdata/nopanic/row19-struct-eq.gno 'nopanic: interface comparison'
refuses testdata/nopanic/row19-array-eq.gno 'nopanic: interface comparison'
refuses testdata/nopanic/row19-struct-key.gno 'a map with an interface key that may hold a float'
refuses testdata/nopanic/goto.gno 'nopanic: goto L'
prove -verify -vacuity $Z3FLAG testdata/nopanic/println.gno
nopanicfailed testdata/nopanic/div-param.gno
nopaniccert testdata/nopanic/panic-guarded.gno
# N1-N7: the ghost text a nopanic body may write is an allow-list, and a
# call to a function whose postcondition nothing checks is refused.
refuses testdata/nopanic/raw-while.gno 'nopanic: raw text in F'
refuses testdata/nopanic/raw-goto.gno 'nopanic: raw text in F'
refuses testdata/nopanic/raw-assign.gno 'nopanic: raw text in F'
refuses testdata/nopanic/raw-macro.gno 'nopanic: raw text in F'
refuses testdata/nopanic/raw-macro-call.gno 'nopanic: raw call to Skip'
refuses testdata/nopanic/raw-nonterm.gno 'nopanic: raw call to Lemma'
refuses testdata/nopanic/ghost-unproved.gno 'nopanic: call to Lie'
refuses testdata/nopanic/ghost-recursive.gno 'nopanic: call to Loop'
refuses testdata/nopanic/ghost-clause.gno 'nopanic: call to Lie'
refuses testdata/nopanic/dec-cond.gno 'nopanic: a conditional decreases'
# N8: a proved caller is not listed when a nopanic callee was refused or failed.
nopanicfailedp testdata/nopanic/callee-refused.gno
nopanicfailed testdata/nopanic/callee-failed.gno
# rev4 (V1-V7): raw text is a closed grammar; author domains/axioms and
# unproved functions are refused; N3 resolves callees by go/types object.
# rev5: assert/fold/unfold/label come back through the token allow-list.
prove -verify -vacuity $Z3FLAG testdata/nopanic/raw-assert.gno
refuses testdata/nopanic/raw-fold.gno 'nopanic: Viper declarations in a file with nopanic functions are unsupported'
prove -verify -vacuity $Z3FLAG testdata/nopanic/raw-label.gno
prove -verify -vacuity $Z3FLAG testdata/nopanic/raw-trigger.gno
refuses testdata/nopanic/raw-brace.gno 'nopanic: raw text in F'
refuses testdata/nopanic/raw-assert-goto.gno 'nopanic: raw text in F'
refuses testdata/nopanic/raw-prefix-goto.gno 'nopanic: raw text in F'
refuses testdata/nopanic/raw-prefix-assign.gno 'nopanic: raw text in F'
refuses testdata/nopanic/raw-prefix-while.gno 'nopanic: raw text in F'
refuses testdata/nopanic/raw-macro-arg.gno 'nopanic: raw call to Skip'
refuses testdata/nopanic/raw-method-arg.gno 'nopanic: raw call to Bad'
refuses testdata/nopanic/raw-contract.gno 'nopanic: raw text in F'
refuses testdata/nopanic/raw-contract-brace.gno 'nopanic: raw text in F'
refuses testdata/nopanic/raw-dec-star.gno 'nopanic: raw call to Lemma'
refuses testdata/nopanic/raw-dec-wild.gno 'nopanic: raw call to Lemma'
refuses testdata/nopanic/raw-inhale.gno 'nopanic: raw call to Lemma'
refuses testdata/nopanic/raw-gno.gno 'nopanic: raw call to G'
refuses testdata/nopanic/spec-domain.gno 'nopanic: Viper declarations in a file with nopanic functions are unsupported'
refuses testdata/nopanic/spec-indent.gno 'nopanic: Viper declarations in a file with nopanic functions are unsupported'
refuses testdata/nopanic/spec-oneline.gno 'nopanic: Viper declarations in a file with nopanic functions are unsupported'
refuses testdata/nopanic/spec-trans.gno 'nopanic: Viper declarations in a file with nopanic functions are unsupported'
refuses testdata/nopanic/spec-decwild.gno 'nopanic: Viper declarations in a file with nopanic functions are unsupported'
refuses testdata/nopanic/call-funcvar.gno 'which is not nopanic'
refuses testdata/nopanic/call-iface-method.gno 'which is not nopanic'
refuses testdata/nopanic/term-range-wild.gno 'nopanic: decreases _'
# rev6 (W1-W9): author Viper declarations in a nopanic file are refused;
# raw text is lexed whole, call args included; a /p package-level global
# write is refused; a loop `decreases`/`invariant` sugar is not raw text.
refuses testdata/nopanic/r6-cmt.gno 'unclosed block comment in raw ghost statement'
refuses testdata/nopanic/r6-call-cmt.gno 'unclosed block comment in raw ghost statement'
refuses testdata/nopanic/r6-ie-lemma.gno 'nopanic: Viper declarations in a file with nopanic functions are unsupported'
refuses testdata/nopanic/r6-ie-pred.gno 'nopanic: Viper declarations in a file with nopanic functions are unsupported'
refuses testdata/nopanic/r6-macro-bare.gno 'nopanic: raw call to R6Skip'
refuses testdata/nopanic/r6-space-call.gno 'nopanic: raw call to R6Ax'
refuses testdata/nopanic/r6-lemma-goto.gno 'nopanic: Viper declarations in a file with nopanic functions are unsupported'
refuses testdata/nopanic/r6-pglobal-write.gno 'nopanic: write to package-level variable counter in Inc'
refuses testdata/nopanic/r6-bodyraw.gno 'nopanic: raw text in R6BodyRaw'
prove -verify -vacuity $Z3FLAG testdata/nopanic/r6-loop-decreases.gno
prove -verify -vacuity $Z3FLAG testdata/nopanic/r6-realm-global.gno
prove -verify -vacuity $Z3FLAG testdata/nopanic/avl/raw-lemma.gno
provemsg -verify -vacuity $Z3FLAG testdata/nopanic/nil-methodvalue.gno '// nopanic: nil'
nopanicfailed testdata/nopanic/raw-fail.gno
nopanicfailed testdata/nopanic/pure-fail.gno
nopanicmsg testdata/nopanic/vacuous.gno 'F (vacuous'
# rev7 (H1-H3): a user declaration shadows a builtin; the author-declaration
# refusal is package-wide; a user -speclib module is not part of the tool.
refuses testdata/nopanic/h1-shmax.gno 'which is not nopanic'
refuses testdata/nopanic/h1-shclear.gno 'which is not nopanic'
refuses testdata/nopanic/h2-pkgdecl 'Viper declarations in a file with nopanic functions are unsupported'
outh3=$(./gnoprove -speclib testdata/nopanic/h3-uslib/lib testdata/nopanic/h3-uslib 2>&1 || true)
if printf '%s\n' "$outh3" | grep -F -- 'nopanic: speclib module my/lie is not part of the tool' > /dev/null; then
	echo "run.sh: testdata/nopanic/h3-uslib: refused user speclib module"
else
	bad "testdata/nopanic/h3-uslib: user speclib module not refused"
fi
# rev8 (N1-N5): builtin-ness is go/types'; raw text is refused package-wide;
# a contradictory encoding is smoke-tested; float32 and narrow-int float
# conversions are refused; a blocked certificate records no nopanic function.
refuses testdata/nopanic/n1-varmax.gno 'which is not nopanic'
refuses testdata/nopanic/n1-varclear.gno 'which is not nopanic'
refuses testdata/nopanic/n2-rawsib.gno 'nopanic: raw text in G'
refuses testdata/nopanic/n2-rawblock.gno 'nopanic: raw text in F'
refuses testdata/nopanic/n2-rawhelper.gno 'nopanic: raw text in G'
prove -verify -vacuity $Z3FLAG testdata/nopanic/n3-float.gno
refuses testdata/fltrt/i8.gno 'nopanic: float conversion to int8 in F is unsupported'
refuses testdata/fltnarrow/i8.gno 'float conversion to int8 in F is unsupported'
refuses testdata/fltnarrow/u64.gno 'nopanic: float conversion to uint64 in F is unsupported'
refuses testdata/fltnarrow/u64n.gno 'float conversion to uint64 in G is unsupported'
refuses testdata/fltnarrow/u8.gno 'float conversion to uint8 in F is unsupported'
refuses testdata/fltnarrow/f32_i16.gno 'float conversion to int16 in F is unsupported'
if ./gnoprove testdata/fltnarrow/const_ok.gno > /dev/null; then
	echo "run.sh: testdata/fltnarrow/const_ok.gno: translated"
else
	bad "testdata/fltnarrow/const_ok.gno: a constant float conversion was refused"
fi
smokedir=$(mktemp -d)
acquire
smokeout=$(./gnoprove -partial -verify -vacuity $Z3FLAG -o "$smokedir/rawsib.vpr" testdata/nopanic/n2-smoke.gno 2>&1 || true)
release
if printf '%s\n' "$smokeout" | grep -F -- 'NOPANIC: none (encoding proves false)' > /dev/null; then
	echo "run.sh: testdata/nopanic/n2-smoke.gno: smoke backstop fired"
else
	bad "testdata/nopanic/n2-smoke.gno: the smoke backstop did not fire"
fi
rm -rf "$smokedir"
# -cert needs the Docker image's digest, so LOCAL=1 cannot write one.
if [ "${LOCAL:-}" = 1 ]; then
	echo "run.sh: testdata/nopanic/n4-cert-blocked.gno: certificate not checked (LOCAL=1)"
else
	certdir=$(mktemp -d)
	acquire
	GNOPROVE_TIMEOUT=1ms ./gnoprove -cert "$certdir/c.json" $Z3FLAG -o "$certdir/n4.vpr" testdata/nopanic/n4-cert-blocked.gno >/dev/null 2>&1 || true
	release
	if grep -q '"nopanic": \[\]' "$certdir/c.json" 2>/dev/null; then
		echo "run.sh: testdata/nopanic/n4-cert-blocked.gno: blocked certificate lists no nopanic function"
	else
		bad "testdata/nopanic/n4-cert-blocked.gno: a blocked certificate still lists nopanic"
	fi
	rm -rf "$certdir"
fi
# rev9 (C7-1..C7-6): range re-reads are refused in nopanic bodies; T292b
# made blank fields, tag collisions and pointer conversions translate.
# T292c models a range subject once in every mode, so its length cannot move.
# T292a: float equality is fEq and float32 rounding is fRound32, so those
# shapes translate; a float map key is still refused, in every mode.
provemsg -verify -vacuity $Z3FLAG testdata/nopanic/c7/float-eq/float-eq.gno '// nopanic: panic'
prove -verify -vacuity $Z3FLAG testdata/nopanic/c7/float-switch/float-switch.gno
refuses testdata/nopanic/c7/float-mapkey/float-mapkey.gno 'a map with a float key is unsupported'
prove -verify -vacuity $Z3FLAG testdata/nopanic/c7/float-eq-ok/float-eq-ok.gno
provemsg -verify -vacuity $Z3FLAG testdata/nopanic/c7/float32-conv/float32-conv.gno '// nopanic: panic'
prove -verify -vacuity $Z3FLAG testdata/nopanic/c7/float32-ok/float32-ok.gno
# T292a challenge fixtures: the reds panic on a NaN test or a rounded value,
# the greens return instead. nopanicfailed and nopanicmsg pin the verdict;
# run.want holds the red functions' expected verification failures.
nopanicfailed testdata/c7/nan/nan.gno
nopanicmsg testdata/c7/nan_ok/nan_ok.gno F
nopanicfailed testdata/c7/f32/f32.gno
nopanicmsg testdata/c7/f32_ok/f32_ok.gno F
# Fix round 1 (A154-A157): a float32 literal is rounded, a float literal is
# named by value, and a shape fEq cannot encode is refused in every mode.
nopanicfailed testdata/c7/f32cmp/f32cmp.gno
nopanicfailed testdata/c7/f32lit/f32lit.gno
nopanicfailed testdata/c7/f32field/f32field.gno
nopanicfailed testdata/c7/flitcoll/flitcoll.gno
refuses testdata/c7/nanswitchbig_np/nanswitchbig_np.gno 'fEq cannot encode'
refuses testdata/c7/nanbig_n/nanbig_n.gno 'fEq cannot encode'
prove -verify -vacuity $Z3FLAG testdata/c7/f32cmp_n/f32cmp_n.gno
prove -verify -vacuity $Z3FLAG testdata/c7/flitcoll_n/flitcoll_n.gno
# A constant past 4096 bits is rounded by go/types, not by the VM: refused.
refuses testdata/c7/bigconst/bigconst.gno 'a constant the VM and go/types compute differently'
refuses testdata/c7/bigints/bigints.gno 'a constant the VM and go/types compute differently'
# A rounded constant imported from another realm is refused where it is used.
out=$(./gnoprove -realms testdata/c7/bigimport -o "$(mktemp -d)" 2>&1 || true)
if printf '%s\n' "$out" | grep -F -- 'use.gno:8: a constant the VM and go/types compute differently' > /dev/null; then
	echo "run.sh: testdata/c7/bigimport: refused"
else
	bad "testdata/c7/bigimport: no refusal"
fi
refuses testdata/c7/bigspec/bigspec.gno 'in `ensures res0 != N`: a constant the VM and go/types compute differently'
refuses testdata/c7/bigarr/bigarr.gno 'array length: a constant the VM and go/types compute differently'
# T295 (A159): interface ==/!= on a boxed float or float struct is fEq.
provemsg -verify -vacuity $Z3FLAG testdata/c7/ifacenan/ifacenan.gno 'ensures res == 1'
provemsg -verify -vacuity $Z3FLAG testdata/c7/ifacenan_st/ifacenan_st.gno 'ensures res == 1'
prove -verify -vacuity $Z3FLAG testdata/c7/ifacenan_ok/ifacenan_ok.gno
provemsg -verify -vacuity $Z3FLAG testdata/c7/ifacearr/ifacearr.gno 'ensures res == 1'
prove -verify -vacuity $Z3FLAG testdata/c7/ifacearr_ok/ifacearr_ok.gno
# T296: interface == on a dynamic type the file cannot see is ifaceEqU, not Ref ==.
provemsg -verify -vacuity $Z3FLAG testdata/c7/iface_foreign/iface_foreign.gno 'ensures res == true'
provemsg -verify -vacuity $Z3FLAG testdata/c7/iface_foreign_sw/iface_foreign_sw.gno 'ensures res == 1'
provemsg -verify -vacuity $Z3FLAG testdata/c7/iface_foreign_fld/iface_foreign_fld.gno 'ensures res == false'
prove -verify -vacuity $Z3FLAG testdata/c7/iface_foreign_ok/iface_foreign_ok.gno
prove -verify -vacuity $Z3FLAG testdata/c7/iface_sentinel_ok/iface_sentinel_ok.gno
# T303: a struct/array interface part of any interface type may hold a foreign NaN.
provemsg -verify -vacuity $Z3FLAG testdata/c7/iface_errfld/iface_errfld.gno 'ensures res == true'
provemsg -verify -vacuity $Z3FLAG testdata/c7/iface_errfld_nest/iface_errfld_nest.gno 'ensures res == true'
provemsg -verify -vacuity $Z3FLAG testdata/c7/iface_namedfld/iface_namedfld.gno 'ensures res == true'
provemsg -verify -vacuity $Z3FLAG testdata/c7/iface_errarr/iface_errarr.gno 'ensures res == true'
provemsg -verify -vacuity $Z3FLAG testdata/c7/iface_errsw/iface_errsw.gno 'ensures res == true'
prove -verify -vacuity $Z3FLAG testdata/c7/iface_errfld_ok/iface_errfld_ok.gno
# T348: a map key holding an interface part may hold a foreign NaN; refused.
refuses testdata/c7/iface_errfld_mapkey/iface_errfld_mapkey.gno 'a map with a key type holding an interface part is unsupported'
refuses testdata/c7/mapkey_errkey/mapkey_errkey.gno 'a map with a key type holding an interface part is unsupported'
refuses testdata/c7/mapkey_arr/mapkey_arr.gno 'a map with a key type holding an interface part is unsupported'
refuses testdata/c7/mapkey_nest/mapkey_nest.gno 'a map with a key type holding an interface part is unsupported'
refuses testdata/c7/mapkey_read/mapkey_read.gno 'a map with a key type holding an interface part is unsupported'
refuses testdata/c7/mapkey_len/mapkey_len.gno 'a map with a key type holding an interface part is unsupported'
refuses testdata/c7/mapkey_param/mapkey_param.gno 'a map with a key type holding an interface part is unsupported'
prove -verify -vacuity $Z3FLAG testdata/c7/mapkey_plain_ok/mapkey_plain_ok.gno
# T267: a derived name (cell, local copy, result, env field) is not a program's.
provemsg -verify -vacuity $Z3FLAG testdata/c7/name_cell/name_cell.gno 'ensures res0 == 2'
provemsg -verify -vacuity $Z3FLAG testdata/c7/name_l/name_l.gno 'ensures res0 == 2'
provemsg -verify -vacuity $Z3FLAG testdata/c7/name_res/name_res.gno 'ensures res0 == 7'
provemsg -verify -vacuity $Z3FLAG testdata/c7/name_env/name_env.gno 'ensures res0 == 2'
provemsg -verify -vacuity $Z3FLAG testdata/c7/name_tmp/name_tmp.gno 'ensures res0 == 1'
prove -verify -vacuity $Z3FLAG testdata/c7/name_ok/name_ok.gno
# T267 A284: a literal's local is not the outer body's temporary.
prove -verify -vacuity $Z3FLAG testdata/c7/name_lit_tmp/name_lit_tmp.gno
# T267 A285: tmp9x is a program local, not temporary tmp9.
prove -verify -vacuity $Z3FLAG testdata/c7/name_tmp_prefix/name_tmp_prefix.gno
refuses testdata/c7/iface_errfld_arr/iface_errfld_arr.gno 'equality on a type holding a float or a blank field is unsupported'
# A181: a local package imported as errors is not the stdlib's: no pointer premise.
provemsg -verify -vacuity $Z3FLAG testdata/c7/iface_errshadow/iface_errshadow.gno 'ensures res == true'
refuses testdata/c7/iface_pnan/iface_pnan.gno 'interface comparison that may hold gno.land/p/translated/iface_pnan.P is unsupported'
refuses testdata/c7/iface_arrany/iface_arrany.gno 'interface comparison that may hold [1]'
# A171: Go skips a blank field when an interface holds the struct.
provemsg -verify -vacuity $Z3FLAG testdata/c7/iblanksw/iblanksw.gno 'ensures res == 0'
provemsg -verify -vacuity $Z3FLAG testdata/c7/iblankany/iblankany.gno 'ensures res == 0'
provemsg -verify -vacuity $Z3FLAG testdata/c7/iblankconc/iblankconc.gno 'ensures res == 0'
prove -verify -vacuity $Z3FLAG testdata/c7/iblank_ok/iblank_ok.gno
# A173-A175: a blank field reached through any: struct field, array, map key.
provemsg -verify -vacuity $Z3FLAG testdata/c7/blank_ifield/blank_ifield.gno 'ensures res == 0'
prove -verify -vacuity $Z3FLAG testdata/c7/blank_ifield_ok/blank_ifield_ok.gno
refuses testdata/c7/blank_arr/blank_arr.gno 'interface comparison that may hold [2]'
refuses testdata/c7/blank_mapkey/blank_mapkey.gno 'a map with an interface key that may hold'
# T292b: blank-field ==, injective tag keys and box-site pointer retag turn
# these refusals into verification failures with the VM's verdict.
provemsg -verify -vacuity $Z3FLAG testdata/nopanic/c7/blank-eq/blank-eq.gno '// nopanic: panic'
prove -verify -vacuity $Z3FLAG testdata/nopanic/c7/blank-ok/blank-ok.gno
provemsg -verify -vacuity $Z3FLAG testdata/nopanic/c7/tag-mangle2/tag-mangle2.gno 'typeOf(x) =='
provemsg -verify -vacuity $Z3FLAG testdata/nopanic/c7/tag-mangle4/tag-mangle4.gno 'typeOf(x) =='
provemsg -verify -vacuity $Z3FLAG testdata/nopanic/c7/tag-struct-int/tag-struct-int.gno 'typeOf(x) =='
prove -verify -vacuity $Z3FLAG testdata/nopanic/c7/tag-ok/tag-ok.gno
refuses testdata/nopanic/c7/ptrconv/ptrconv.gno 'converting a *A to *B is unsupported'
prove -verify -vacuity $Z3FLAG testdata/nopanic/c7/ptrconv-ok/ptrconv-ok.gno
provemsg -verify -vacuity $Z3FLAG testdata/c7/blank/blank.gno '// nopanic: panic'
nopanicmsg testdata/c7/blank_ok/blank_ok.gno F
# A163: a map keys on the value without its blank fields, nested ones too.
provemsg -verify -vacuity $Z3FLAG testdata/c7/mapblank/mapblank.gno 'ensures res0 =='
provemsg -verify -vacuity $Z3FLAG testdata/c7/mapblank_nest/mapblank_nest.gno 'ensures res0 =='
prove -verify -vacuity $Z3FLAG testdata/c7/mapblank_ok/mapblank_ok.gno
provemsg -verify -vacuity $Z3FLAG testdata/c7/tagkey/tagkey.gno 'typeOf(x) =='
nopanicmsg testdata/c7/tagkey_ok/tagkey_ok.gno Use
refuses testdata/c7/ptrconv/ptrconv.gno 'converting a *A to *B is unsupported'
refuses testdata/c7/ptrconv_ok/ptrconv_ok.gno 'converting a *A to *B is unsupported'
# a write through a converted pointer changes the type of the value there,
# which the model keeps, so the conversion is refused
refuses testdata/c7/ptrid/ptrid.gno 'converting a *A to *B is unsupported'
refuses testdata/c7/ptrid_ok/ptrid_ok.gno 'converting a *A to *B is unsupported'
refuses testdata/c7/ptrwrite/ptrwrite.gno 'converting a *A to *B is unsupported'
refuses testdata/c7/ptrwrite_n/ptrwrite_n.gno 'converting a *A to *B is unsupported'
provemsg -verify -vacuity $Z3FLAG testdata/c7/ptrshape_n/ptrshape_n.gno 'res0 == 5'
provemsg -verify -vacuity $Z3FLAG testdata/c7/tagqual/tagqual.gno 'res0 == true'
prove -verify -vacuity $Z3FLAG testdata/c7/tagqual_ok/tagqual_ok.gno
nopanicmsg testdata/c7/tagqual_ok/tagqual_ok.gno Use
# an element write through a struct value's nested array rebuilds every row
# and value on the way out (T304)
prove -verify -vacuity $Z3FLAG testdata/c7/arrfld_assign/arrfld_assign.gno
prove -verify -vacuity $Z3FLAG testdata/c7/arrfld_deep/arrfld_deep.gno
provemsg -verify -vacuity $Z3FLAG testdata/c7/arrfld_assign_bad/arrfld_assign_bad.gno 'ensures res == 8'
# a tuple write's outer index is the one read before the tuple's writes
prove -verify -vacuity $Z3FLAG testdata/c7/arrfld_tuple/arrfld_tuple.gno
provemsg -verify -vacuity $Z3FLAG testdata/c7/arrfld_tuple_bad/arrfld_tuple_bad.gno 'ensures res == 0'
provemsg -verify -vacuity $Z3FLAG testdata/nopanic/c7/range/range.gno '// nopanic: panic'
prove -verify -vacuity $Z3FLAG testdata/nopanic/c7/range-ok/range-ok.gno
# T292c: the subject is read once, so a body that rebinds it still panics.
provemsg -verify -vacuity $Z3FLAG testdata/c7/rangere/rangere.gno '// nopanic: panic'
# T292c normal mode: the corrected walk leaves G's own invariant unverified.
provemsg -verify -vacuity $Z3FLAG testdata/c7/norm1/norm1.gno 'i_range <= 1'
prove -verify -vacuity $Z3FLAG testdata/c7/norm3b/norm3b.gno
prove -verify -vacuity $Z3FLAG testdata/c7/narr6/narr6.gno
# T300 (A172): grants over pointer globals the package may alias are refused.
refuses testdata/c7/globalias/globalias.gno 'requires over ga and gb is unsupported'
refuses testdata/c7/globalias_same/globalias_same.gno 'requires over ga and gb is unsupported'
refuses testdata/c7/globalias_eq/globalias_eq.gno 'requires over ga and gb is unsupported'
refuses testdata/c7/globalias_link/globalias_link.gno 'requires over ga and gb is unsupported'
prove -verify -vacuity $Z3FLAG testdata/c7/globalias_ok/globalias_ok.gno
# A175: a predicate grant counts by the fields its body owns.
refuses testdata/c7/globalias_pred/globalias_pred.gno 'requires over ga and gb is unsupported'
refuses testdata/c7/globalias_pred2/globalias_pred2.gno 'requires over ga and gb is unsupported'
prove -verify -vacuity $Z3FLAG testdata/c7/globalias_pred_ok/globalias_pred_ok.gno
# A176: a predicate grant is checked as the direct grants its body makes; a
# recursive body refuses beside any other global grant.
refuses testdata/c7/globalias_nest/globalias_nest.gno 'requires over gh and ga is unsupported'
refuses testdata/c7/globalias_slice/globalias_slice.gno 'requires over gs and ga is unsupported'
refuses testdata/c7/globalias_embed/globalias_embed.gno 'requires over ge and ga is unsupported'
refuses testdata/c7/globalias_list/globalias_list.gno 'requires over gl and gl is unsupported'
prove -verify -vacuity $Z3FLAG testdata/c7/globalias_slice_ok/globalias_slice_ok.gno
# A177: every formal is bound; an opaque body matches any key on its globals.
refuses testdata/c7/globalias_two/globalias_two.gno 'requires over ga and gb is unsupported'
prove -verify -vacuity $Z3FLAG testdata/c7/globalias_two_ok/globalias_two_ok.gno
refuses testdata/c7/globalias_map/globalias_map.gno 'requires over gm and ga is unsupported'
prove -verify -vacuity $Z3FLAG testdata/c7/globalias_abs/globalias_abs.gno
prove -verify -vacuity $Z3FLAG testdata/c7/globalias_depth8/globalias_depth8.gno
refuses testdata/c7/globalias_depth9/globalias_depth9.gno 'requires over ga and gc is unsupported'
# T301: an entry formal's grant beside a global's, map/slice/interface globals
# that share storage, and one location granted twice in whole.
refuses testdata/c7/globalias_param/globalias_param.gno 'requires over p and ga is unsupported'
prove -verify -vacuity $Z3FLAG testdata/c7/globalias_param_ok/globalias_param_ok.gno
prove -verify -vacuity $Z3FLAG testdata/c7/globalias_param_inner/globalias_param_inner.gno
refuses testdata/c7/globalias_mapsh/globalias_mapsh.gno 'requires over m2 and m1 is unsupported'
prove -verify -vacuity $Z3FLAG testdata/c7/globalias_mapsh_ok/globalias_mapsh_ok.gno
refuses testdata/c7/globalias_sliceptr/globalias_sliceptr.gno 'requires over s1 and s2 is unsupported'
refuses testdata/c7/globalias_iface/globalias_iface.gno 'requires over i1 and i2 is unsupported'
refuses testdata/c7/globalias_dup/globalias_dup.gno 'requires grants ga.n more than whole'
refuses testdata/c7/globalias_dup_pred/globalias_dup_pred.gno 'requires grants ga.n more than whole'
prove -verify -vacuity $Z3FLAG testdata/c7/globalias_dup_ok/globalias_dup_ok.gno
refuses testdata/c7/globalias_param_any/globalias_param_any.gno 'requires over x and ga is unsupported'
refuses testdata/c7/globalias_param_slice/globalias_param_slice.gno 'requires over s and ga is unsupported'
prove -verify -vacuity $Z3FLAG testdata/c7/globalias_param_val/globalias_param_val.gno
refuses testdata/c7/globalias_dup_part/globalias_dup_part.gno 'requires grants ga.n more than whole'
refuses testdata/c7/globalias_dup_three/globalias_dup_three.gno 'requires grants ga.n more than whole'
refuses testdata/c7/globalias_over_one/globalias_over_one.gno 'requires grants ga.n more than whole'
refuses testdata/c7/globalias_pred_owns2/globalias_pred_owns2.gno 'requires grants ga.n more than whole'
refuses testdata/c7/globalias_pred_reads3/globalias_pred_reads3.gno 'requires grants ga.n more than whole'
refuses testdata/c7/globalias_wild/globalias_wild.gno 'requires grants ga.n more than whole'
# T302: a parameter alias the contract relies on prints a separation premise
# (D5, printed not refused); fixtures that must verify with none.
premise() { mine || return 0; prove1 -verify -vacuity $Z3FLAG "$1"; printf '%s\n' "$out" | grep -F -- "$2" > /dev/null ||
	{ bad "$1: no premise [$2]"; return 0; }
	printf '%s\n' "$out" | grep -E '^verified [0-9]+ functions' > /dev/null || { bad "$1: not verified"; return 0; }; }
nopremise() { mine || return 0; prove1 -verify -vacuity $Z3FLAG "$1"; ! printf '%s\n' "$out" | grep -E -- 'separation: [^,]*( != |not all one object)' > /dev/null ||
	{ bad "$1: unexpected separation premise"; return 0; }; }
premise testdata/c7/paramalias_int/paramalias_int.gno 'separation: p != q assumed by Div'
premise testdata/c7/paramalias_sval/paramalias_sval.gno 'separation: s.p != s.q assumed by Bump'
premise testdata/c7/paramalias_link/paramalias_link.gno 'separation: p != p.next assumed by Bump'
premise testdata/c7/paramalias_idx/paramalias_idx.gno 'separation: s[i] != s[j] assumed by Bump'
premise testdata/c7/paramalias_three/paramalias_three.gno 'separation: p, q, r not all one object, assumed by Same'
premise testdata/c7/paramalias_glob/paramalias_glob.gno 'separation: p != h assumed by Div'
premise testdata/c7/paramalias_pq/paramalias_pq.gno 'separation: p != q assumed by Bump'
refuses testdata/c7/paramalias_esc/paramalias_esc.gno 'the tickets bump asks for hold together only where p != q'
premise testdata/c7/paramalias_each/paramalias_each.gno 'separation: m[k] is no other object granted n'
premise testdata/c7/paramalias_eachtwo/paramalias_eachtwo.gno 'separation: qs[i] is no other object granted n'
premise testdata/c7/paramalias_cond_sval/paramalias_cond_sval.gno 'separation: s.p != s.q assumed by Bump'
premise testdata/c7/paramalias_cond_link/paramalias_cond_link.gno 'separation: p != p.next assumed by Bump'
refuses testdata/c7/paramalias_cond_esc/paramalias_cond_esc.gno 'the tickets bump asks for hold together only where p != q'
premise testdata/c7/paramalias_cond_orguard/paramalias_cond_orguard.gno 'separation: p != q assumed by Bump'
premise testdata/c7/paramalias_cond_tailor/paramalias_cond_tailor.gno 'separation: p != q assumed by Bump'
premise testdata/c7/paramalias_cond_notguard/paramalias_cond_notguard.gno 'separation: p != q assumed by Bump'
premise testdata/c7/paramalias_cond_eqfalse/paramalias_cond_eqfalse.gno 'separation: p != q assumed by Bump'
premise testdata/c7/paramalias_tree_field/paramalias_tree_field.gno 'separation: a.T != b.T assumed by F'
premise testdata/c7/paramalias_tree_two/paramalias_tree_two.gno 'separation: p.T != p.U assumed by G'
premise testdata/c7/ticketnil_bundle_in/ticketnil_bundle_in.gno 'G: t != nil'
premise testdata/c7/ticketnil_bundle_out/ticketnil_bundle_out.gno 'G: t != nil'
premise testdata/c7/ticketnil_type/ticketnil_type.gno 'G: x holds a *T'
premise testdata/c7/paramalias_each_two/paramalias_each_two.gno 'separation: the granted slots of s and the granted slots of t are different places, assumed by F'
premise testdata/c7/paramalias_sval_two_methods/paramalias_sval_two_methods.gno 'separation: s.a != s.b assumed by (S).F ('
premise testdata/c7/paramalias_sval_four/paramalias_sval_four.gno 'separation: no 3 of s.a, s.b, s.c, s.d are one object, assumed by (S).F'
premise testdata/c7/paramalias_slots/paramalias_slots.gno 'separation: the granted slots of s and the granted slots of t are different places, assumed by F'
premise testdata/c7/paramalias_slots_one/paramalias_slots_one.gno 'separation: the granted slots of s and t[0] are different places, assumed by F'
premise testdata/c7/paramalias_map_place/paramalias_map_place.gno 'F: m[k + 1] != nil'
premise testdata/c7/paramalias_tree_values/paramalias_tree_values.gno 'F: every value kept in t is an int64 of at least 0'
premise testdata/c7/paramalias_tree_objects/paramalias_tree_objects.gno 'F: every value kept in t is a *T that is not nil, and none is kept under two keys'
premise testdata/c7/paramalias_btree_objects/paramalias_btree_objects.gno 'F: no value kept in t is nil, and none is kept under two keys'
nopremise testdata/c7/paramalias_fields_ok/paramalias_fields_ok.gno
nopremise testdata/c7/paramalias_val_ok/paramalias_val_ok.gno
nopremise testdata/c7/paramalias_types_ok/paramalias_types_ok.gno
nopremise testdata/c7/paramalias_nonentry_ok/paramalias_nonentry_ok.gno
nopremise testdata/c7/paramalias_bodiless_ok/paramalias_bodiless_ok.gno
nopremise testdata/c7/paramalias_cond_ok/paramalias_cond_ok.gno
premise testdata/c8/entryhalf/entryhalf.gno 'panics: Stops does not panic after it writes what `invariant total >= 0` reads'
premise testdata/c8/purehalf/purehalf.gno 'panics: no call of strings.Repeat in Set panics after a write there'
premise testdata/c8/localhalf/localhalf.gno 'panics: Run does not panic after it writes what `invariant acc(c.n) && c.n == 0` reads'
premise testdata/c8/typehalf/typehalf.gno 'panics: (*Counter).Set does not panic after it writes to c'
premise testdata/c8/rawcall/rawcall.gno 'F: five is called here in the proof only (raw call)'
premise testdata/c8/keeps/keeps.gno 'nopanic: what Keep gets from x may be stored: it holds no realm value'
premise testdata/c8/selfany/selfany.gno 'nopanic: no any that Get reads leads back to itself through pointers alone'
# rev10 (C8-1, C8-2): compound ops are the expanded `l = l op rhs`, and a
# store through *p carries the load's nil assert; map inc/dec is a nil map.
provemsg -verify -vacuity $Z3FLAG testdata/nopanic/c8/cshl/cshl.gno '// nopanic: shift'
prove -verify -vacuity $Z3FLAG testdata/nopanic/c8/cshl-ok/cshl-ok.gno
provemsg -verify -vacuity $Z3FLAG testdata/nopanic/c8/derefw0/derefw0.gno '// nopanic: nil'
prove -verify -vacuity $Z3FLAG testdata/nopanic/c8/derefw0-ok/derefw0-ok.gno
provemsg -verify -vacuity $Z3FLAG testdata/nopanic/c8/cdiv/cdiv.gno '// nopanic: division'
prove -verify -vacuity $Z3FLAG testdata/nopanic/c8/cdiv-ok/cdiv-ok.gno
provemsg -verify -vacuity $Z3FLAG testdata/nopanic/c8/crem/crem.gno '// nopanic: division'
prove -verify -vacuity $Z3FLAG testdata/nopanic/c8/crem-ok/crem-ok.gno
refuses testdata/nopanic/c8/mapinc/mapinc.gno 'nopanic: nil map write'
prove -verify -vacuity $Z3FLAG testdata/nopanic/c8/mapinc-ok/mapinc-ok.gno
# rev10c (C9-1, A131): a selector that steps through an implicit embedded
# pointer dereferences it with no assert, so it is refused; an explicit
# pointer the translator guards still verifies.
refuses testdata/nopanic/c9/zcall2/zcall2.gno 'nopanic: implicit pointer step in s.M'
prove -verify -vacuity $Z3FLAG testdata/nopanic/c9/zcall2-ok/zcall2-ok.gno
refuses testdata/nopanic/c9/zcall6/zcall6.gno 'nopanic: implicit pointer step in s.M'
prove -verify -vacuity $Z3FLAG testdata/nopanic/c9/zcall6-ok/zcall6-ok.gno
refuses testdata/nopanic/c9/zfield/zfield.gno 'nopanic: implicit pointer step in s.f'
prove -verify -vacuity $Z3FLAG testdata/nopanic/c9/zfield-ok/zfield-ok.gno
# rev10d (C9-2, A132): the walker found a body by line only, so a second
# function on the same line got the first one's body and was listed NOPANIC
# with no nil assert; the body is now matched by line and column.
refuses testdata/nopanic/c9/sameline/sameline.gno 'nopanic: implicit pointer step in s.M'
refuses testdata/nopanic/c9/sameline2/sameline2.gno 'nopanic: implicit pointer step in s.M'
# nopanic if C (T293): npif <file> <clause|-> <listed...>: with "-" the file
# verifies, else it fails on a line or message holding <clause>; the verified
# NOPANIC line names exactly <listed> (failures are not in run.want).
npif() {
	mine || return 0
	f=$1 clause=$2; shift 2
	acquire
	ask -verify -vacuity $Z3FLAG "$f"
	release
	if [ "$clause" = - ]; then
		printf '%s\n' "$out" | grep -E -- '^verified [0-9]+ functions$' > /dev/null && [ "$rc" = 0 ] ||
			{ printf '%s\n' "$out"; bad "$f: does not verify"; return 0; }
	else
		vpr=$(printf '%s\n' "$out" | sed -n "s|^$f -> \(.*\) ([0-9]* lines)\$|\1|p" | tail -1)
		hit=$(printf '%s\n' "$out" | grep -F -- '.vpr@' | grep -vi -- warning |
			sed -n 's/.*\.vpr@\([0-9]*\)\..*/\1/p' | while read -r l; do sed -n "${l}p" "$vpr"; done)
		[ "$rc" != 0 ] && printf '%s\n%s\n' "$out" "$hit" | grep -F -- "$clause" > /dev/null ||
			{ printf '%s\n' "$out"; bad "$f: no failure on [$clause]"; return 0; }
	fi
	got=$(printf '%s\n' "$out" | grep -F -- 'NOPANIC (' | sed 's/^NOPANIC ([^)]*): //' |
		grep -oE -- '(^|, )[A-Za-z_][A-Za-z0-9_.]* \(' | sed -E 's/^, //; s/ \($//' | tr '\n' ' ')
	[ "$got" = "${*:+$* }" ] ||
		{ bad "$f: NOPANIC lists [${got% }], want [$*]"; return 0; }
	[ "$clause" = - ] && clause=verifies
	echo "run.sh: $f: $clause; NOPANIC [$*]"
}
echo "--- nopanic if C (T293): C bounds the claim; a nopanic caller proves C at the call"
d=testdata/nopanic/if
npif $d/pass_div.gno - F
npif $d/fail_inside_C.gno '// nopanic: panic'
npif $d/ensures_outside_C.gno 'Postcondition of F might not hold'
npif $d/entry_snapshot.gno '// nopanic: panic'
npif $d/guarded_cut.gno '// nopanic: panic'
npif $d/npif_ill_defined.gno 'Precondition of function pos'
npif $d/typeassert_uncond.gno 'typeOf'
npif $d/loop_return_ok.gno - F
npif $d/loop_return_bad.gno '// nopanic: panic'
npif $d/wrap_add.gno '// nopanic: panic'
npif $d/wrap_ok.gno - F
npif $d/paren_cond.gno - F
nopanicmsg $d/pass_div.gno 'F (if b != 0'
refuses $d/refused_old.gno 'nopanic if: old(...) in F is unsupported'
refuses $d/refused_quant.gno 'nopanic if: a quantifier in F is unsupported'
refuses $d/refused_realm.gno 'nopanic if: a realm value in F is unsupported'
refuses $d/word_refused.gno 'nopanic if: the word "when" after nopanic in F is unsupported'
npif $d/caller_ok.gno - Deposit Add
npif $d/caller_bad.gno '// nopanic: callee condition' Deposit
npif $d/caller_plain.gno - Deposit
npif $d/caller_state.gno '// nopanic: callee condition' Deposit
npif $d/caller_sidearg.gno '// nopanic: callee condition' Deposit bump
npif $d/caller_rec_ok.gno - F
npif $d/caller_rec_bad.gno '// nopanic: callee condition'
npif $d/global_only_in_C.gno - F
# T355: a literal lifted out of a method must not inherit the receiver's type
# invariant. One that captures the receiver gets no field access; one with a
# same-named parameter must fail on its assert, not on an inherited assumption.
prove -verify -vacuity $Z3FLAG testdata/lit_invariant/lit_ok.gno
provemsg -verify -vacuity $Z3FLAG testdata/lit_invariant/lit_noassume.gno 'lit1_env_led.Ledger_total'
refuses testdata/lit_invariant/lit_param.gno 'a result of (*Ledger).Check holds a Ledger'
# T356: a call that may re-enter owes the type invariant of every *T it is
# handed, not only of the receiver's; one that cannot be bounded is refused.
provemsg -verify -vacuity $Z3FLAG testdata/reentry_arg/broken/broken_arg.gno 'assert x.Ledger_total >= 0'
prove -verify -vacuity $Z3FLAG testdata/reentry_arg/ok/ok_arg.gno
# A type invariant a sibling file may break is refused in a one-file run.
refuses testdata/reentry_arg/sibling/a.gno 'because b.gno may break it'
# A variadic tail is checked per element, on the argument's own term.
prove -verify -vacuity $Z3FLAG testdata/reentry_arg/variadic_ok/v_ok.gno
provemsg -verify -vacuity $Z3FLAG testdata/reentry_arg/variadic_bad/v_bad.gno 'assert x.Ledger_total >= 0'
# An interface parameter hands the argument's own type: any, a named
# interface and a variadic ...any all owe the argument's invariant.
provemsg -verify -vacuity $Z3FLAG testdata/reentry_arg/iface_any_bad/iface_any_bad.gno 'assert x.Ledger_total >= 0'
prove -verify -vacuity $Z3FLAG testdata/reentry_arg/iface_any_ok/iface_any_ok.gno
provemsg -verify -vacuity $Z3FLAG testdata/reentry_arg/iface_named_bad/iface_named_bad.gno 'assert x.Ledger_total >= 0'
prove -verify -vacuity $Z3FLAG testdata/reentry_arg/iface_named_ok/iface_named_ok.gno
provemsg -verify -vacuity $Z3FLAG testdata/reentry_arg/iface_vany_bad/iface_vany_bad.gno 'assert x.Ledger_total >= 0'
# The operand of an interface call, a T by value and a value field of an
# argument are handed to the unknown code too, and owe the invariant.
provemsg -verify -vacuity $Z3FLAG testdata/reentry_arg/recv_bad/recv_bad.gno 'assert (typeOf(t) == 1 ==> (t.Ledger_total >= 0))'
prove -verify -vacuity $Z3FLAG testdata/reentry_arg/recv_ok/recv_ok.gno
provemsg -verify -vacuity $Z3FLAG testdata/reentry_arg/val_bad/val_bad.gno 'assert Ledger_v_mk(x.Ledger_total).Ledger_v_total >= 0'
prove -verify -vacuity $Z3FLAG testdata/reentry_arg/val_ok/val_ok.gno
provemsg -verify -vacuity $Z3FLAG testdata/reentry_arg/box_bad/box_bad.gno 'assert b.Box_L.Ledger_v_total >= 0'
prove -verify -vacuity $Z3FLAG testdata/reentry_arg/box_ok/box_ok.gno
# drifted <cert> <file> <text>: the certificate no longer rechecks, and the
# file translated today is refused for this reason (asked of a translation,
# not of the recheck, which stops first if the source moved since);
# testdata/certs/certs-drift.md says why the old certificate is kept.
drifted() {
	mine || return 0
	if [ "${LOCAL:-}" = 1 ]; then echo "run.sh: $1: not rechecked (LOCAL=1)"; return 0; fi
	./gnoprove -recheck "$1" $Z3FLAG "$2" > /dev/null 2>&1 && { bad "$1 rechecks again: take it off certs-drift.md"; return 0; }
	out=$(./gnoprove -o "$fails.drift.vpr" "$2" 2>&1) || true; rm -f "$fails.drift.vpr"
	case "$out" in *"$3"*) echo "$1: refused as certs-drift.md says" ;; *) printf '%s\n' "$out"; bad "$1: refused for another reason" ;; esac
}
echo "--- certificates: re-run what testdata/certs claims, and compare"
# The certificate is the claim; this is the check that falsifies it. A
# difference here means the stored certificate is wrong, not the run.
acquire
# the other golden pages' certificates are rechecked beside their cases
recheck docs/golden/grc721/certificate.json -pkgpath gno.land/p/nt/grc721/v0 $Z3FLAG docs/golden/grc721/grc721.gno
recheck testdata/certs/ownable.json $Z3FLAG corpus/gno.land/p/nt/ownable/v0/ownable_excerpt.gno
recheck testdata/certs/grc20-ledger.json $Z3FLAG corpus/gno.land/p/nt/grc20/v0/ledger.gno
recheck testdata/certs/grc20-token.json  $Z3FLAG corpus/gno.land/p/nt/grc20/v0/token.gno
drifted testdata/certs/grc721-ledger.json corpus/gno.land/p/nt/grc721/v0/ledger.gno 'an opaque call inside a loop with a quantified invariant'
recheck testdata/certs/grc721-token.json   $Z3FLAG corpus/gno.land/p/nt/grc721/v0/token.gno
drifted testdata/certs/grc721-tellers.json corpus/gno.land/p/nt/grc721/v0/tellers.gno 'an opaque call inside a loop with a quantified invariant'
release
echo "--- negative tests (expected to report an error):"
mustfail 130 -partial -verify -vacuity $Z3FLAG testdata/bad.gno
mustfail 1 -verify -vacuity $Z3FLAG testdata/badlatchalias.gno
mustfail 1 -verify -vacuity $Z3FLAG testdata/c7/discard_div/discard_div.gno
mustfail 1 -verify -vacuity $Z3FLAG testdata/badinvariant.gno
[ -n "$POSITIVE" ] && finish
must sh scripts/check-verbatim.sh
must sh scripts/check-agree.sh
must sh scripts/check-frame.sh
must sh scripts/check-vacuity.sh
must sh scripts/check-avlgen.sh
finish
