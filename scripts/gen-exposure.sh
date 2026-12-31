#!/bin/sh
# The exposure generator's run (T111): exposure-gen writes fixtures from a
# shape catalogue; each victim is translated with -realms (no prover) and
# classed REFUSED, UNSUPPORTED or MISS (accepted). Every MISS and a fixed
# sample of REFUSED run on the VM; a run that panics readonly or keeps the
# invariant is NOT-A-HOLE. Writes oracle/EXPOSURE_GEN.
#
# -ci: translation only, no VM; fails on an accepted fixture EXPOSURE_GEN
# does not list (a recorded MISS finding or NOT-A-HOLE), or a refused control it
# does not list. Two are listed: another realm's object is judged by its type.
set -eu
cd "$(dirname "$0")/.."
GNO=$(cd "${GNO:-${GNOROOT:-../gno}}" && pwd)
export GNOROOT="$GNO"
CI=0
[ "${1:-}" = -ci ] && CI=1
TMP=$(mktemp -d)
trap 'rm -rf "$TMP"' EXIT
go build -o "$TMP/gnoprove" .
go run ./exposure-gen -out "$TMP/gen" > /dev/null
: > "$TMP/class"
for d in "$TMP"/gen/*/; do
	n=$(basename "$d")
	"$TMP/gnoprove" -realms "$d" -o "$TMP/vpr/$n" > /dev/null 2> "$TMP/err" || true
	grep -F 'v.gno' "$TMP/err" | sed "s|$TMP/gen/||; s|//|/|" > "$TMP/verr" || true
	if grep -q 'names tree' "$TMP/verr"; then
		echo "REFUSED $n" >> "$TMP/class"
	elif [ -s "$TMP/verr" ]; then
		echo "UNSUPPORTED $n $(head -1 "$TMP/verr")" >> "$TMP/class"
	else
		echo "ACCEPTED $n" >> "$TMP/class"
	fi
done
count() { grep -c "$1" "$TMP/class" || true; }
ctl_ref=$(grep -E '^(REFUSED|UNSUPPORTED) ctl-' "$TMP/class" || true)
if [ "$CI" = 1 ]; then
	bad=0
	for n in $(awk '$1 == "ACCEPTED" && $2 !~ /^ctl-/ {print $2}' "$TMP/class"); do
		awk -v n="$n" '($1 == "NOT-A-HOLE" || $1 == "MISS") && $2 == n {f = 1} END {exit !f}' oracle/EXPOSURE_GEN ||
			{ echo "gen-exposure: MISS $n (accepted, not recorded in oracle/EXPOSURE_GEN)"; bad=1; }
	done
	for n in $(printf '%s\n' "$ctl_ref" | awk '{print $2}'); do # a cost the file records passes
		grep -Eq "^(REFUSED|UNSUPPORTED) $n( |$)" oracle/EXPOSURE_GEN ||
			{ echo "gen-exposure: over-strict control: $n"; bad=1; }
	done
	echo "gen-exposure -ci: $(grep -vc ' ctl-' "$TMP/class") fixtures, $(count '^REFUSED') refused, $(grep -v ' ctl-' "$TMP/class" | grep -c '^ACCEPTED' || true) accepted"
	exit $bad
fi

# The VM side, as check-premises.sh runs the realm oracles.
sh scripts/check-gnoroot.sh > /dev/null
BIN=${GNOBIN:-/tmp/gnoprove-gno}
[ -x "$BIN" ] || go build -C "$GNO" -o "$BIN" ./gnovm/cmd/gno
mkdir -p "$TMP/gnohome" "$TMP/ws"
: > "$TMP/ws/gnowork.toml"
python3 -I - "$GNO/examples" "$TMP/gnohome/pkg/mod" <<'PY'
import hashlib, os, shutil, sys
src, mod = sys.argv[1], sys.argv[2]
CH = "qpzry9x8gf2tvdw0s3jn54khce6mua7l"
def bech32(data):
    acc = bits = 0; out = []
    for b in data:
        acc = (acc << 8) | b; bits += 8
        while bits >= 5: bits -= 5; out.append((acc >> bits) & 31)
    if bits: out.append((acc << (5 - bits)) & 31)
    c = 1
    for x in [3, 0, 7] + out + [0] * 6:
        top = c >> 25; c = (c & 0x1ffffff) << 5 ^ x
        for i, g in enumerate([0x3b6a57b2, 0x26508e6d, 0x1ea119fa, 0x3d4233dd, 0x2a1462b3]):
            c ^= g if (top >> i) & 1 else 0
    c ^= 1
    return "g1" + "".join(CH[d] for d in out + [(c >> 5 * (5 - i)) & 31 for i in range(6)])
os.makedirs(os.path.join(mod, ".markers"), exist_ok=True)
for d, _, files in os.walk(os.path.join(src, "gno.land")):
    if "gnomod.toml" not in files:
        continue
    pkg = os.path.relpath(d, src); to = os.path.join(mod, pkg); os.makedirs(to, exist_ok=True)
    for sub in (d, os.path.join(d, "filetests")):
        for f in (os.listdir(sub) if os.path.isdir(sub) else []):
            if os.path.isfile(os.path.join(sub, f)): shutil.copy(os.path.join(sub, f), to)
    addr = bech32(hashlib.sha256(("pkgPath:" + pkg).encode()).digest()[:20])
    open(os.path.join(mod, ".markers", addr), "w").close()
PY
# every accepted fixture, every 6th refused one (sorted by name), and every
# value-field and append shape (T110: a_nested_val_*, b_store_valfield, b_append_nil*, e_lit_setter, c_pheld_field, b_param_shadow, d_local_shadows_fn)
{ awk '$1 == "ACCEPTED" && $2 !~ /^ctl-/ {print $2}' "$TMP/class"
	awk '$1 == "REFUSED" {if (i++ % 6 == 0 || $2 ~ /nested_val|store_valfield|append_nil|lit_setter|pheld_field|param_shadow|local_shadows_fn/) print $2}' "$TMP/class"; } > "$TMP/vmset"
: > "$TMP/vm"
while read -r n; do
	id=$(sed -n 's|^// PKGPATH: gno.land/r/gnoprove/gen/\(g[0-9]*\)v$|\1|p' "$TMP/gen/$n/v.gno")
	cp -R "$TMP/gen/$n/oracle" "$TMP/ws/$id"
	if out=$(cd "$TMP/ws" && GNOHOME="$TMP/gnohome" GNOROOT="$GNO" "$BIN" test "./$id/" 2>&1); then
		echo "BROKEN $n" >> "$TMP/vm"
	else
		why=$(printf '%s\n' "$out" | grep -m1 -oE 'readonly[^"]*|invariant true|total [0-9]+ sum [0-9]+ invariant (true|false)' || true)
		case "$why" in
		*readonly* | *"invariant true"*) echo "NOT-A-HOLE $n ${why:-}" >> "$TMP/vm" ;;
		*) echo "VM-ERROR $n" >> "$TMP/vm"; printf '%s\n' "$out" | tail -15 > "$TMP/vmerr.$n" ;;
		esac
	fi
done < "$TMP/vmset"
gen=$(grep -vc ' ctl-' "$TMP/class")
nctl=$(grep -c ' ctl-' "$TMP/class")
misses=0
for n in $(awk '$1 == "ACCEPTED" && $2 !~ /^ctl-/ {print $2}' "$TMP/class"); do
	grep -qx "BROKEN $n" "$TMP/vm" && misses=$((misses + 1))
done
{
	echo "# oracle/EXPOSURE_GEN: written by gen-exposure.sh from exposure-gen's catalogue (T111)."
	echo "# A fixture's name is its shapes in order (a literal, b binding, c container, d call) and its escape (e)."
	echo "# vm-confirmed: VM runs where a holder broke sum(tree) == total with no entry of V running."
	echo "generated: $gen"
	echo "refused: $(grep -v ' ctl-' "$TMP/class" | grep -c '^REFUSED' || true)"
	echo "unsupported: $(grep -v ' ctl-' "$TMP/class" | grep -c '^UNSUPPORTED' || true)"
	echo "accepted: $(grep -v ' ctl-' "$TMP/class" | grep -c '^ACCEPTED' || true)"
	echo "misses: $misses"
	echo "vm-run: $(wc -l < "$TMP/vmset" | tr -d ' ')"
	echo "vm-confirmed: $(grep -c '^BROKEN' "$TMP/vm" || true)"
	echo "not-a-hole: $(grep -c '^NOT-A-HOLE' "$TMP/vm" || true)"
	echo "vm-error: $(grep -c '^VM-ERROR' "$TMP/vm" || true)"
	echo "over-strict controls: $(printf '%s' "$ctl_ref" | grep -c . || true) of $nctl refused"
	echo
	echo "== shape classes (fixtures using each)"
	awk '$2 !~ /^ctl-/ {print $2}' "$TMP/class" | tr '.' '\n' | sed 's/_.*//' | sort | uniq -c | awk '{print $2 ": " $1}'
	echo
	echo "== MISS (accepted, and the VM broke the invariant), by finding"
	echo "# F1: an own-typed object handed out (returned, stored, behind an interface or as a method value's"
	echo "#     receiver) whose method returns its unexported field: the holder calls the method, but"
	echo "#     expose() reads only exported fields of own types and an exported method's receiver is ext."
	echo "# F2: a function literal passed to an own function that returns it: escapeScan trusts the own"
	echo "#     callee, so the literal's captures and results are no exit though the literal is exposed."
	echo "# F1 and F2 closed by T112 (pinned: testdata/realms/gen-f1-*, gen-f2-*, oracle/realms/genf)."
	for n in $(awk '$1 == "ACCEPTED" && $2 !~ /^ctl-/ {print $2}' "$TMP/class"); do
		grep -qx "BROKEN $n" "$TMP/vm" || continue
		case "$n" in *c_closure_*.d_*) f=F2 ;; *unexported_getter* | *iface_own* | *c_methval* | *methval_ret*) f=F1 ;; *) f=NEW ;; esac
		echo "MISS $n $f: $(sed -n 's/^\/\/ total/total/p' "$TMP/gen/$n/oracle/"z_*_filetest.gno)"
	done
	echo
	echo "== NOT-A-HOLE (the VM run panicked readonly or kept the invariant)"
	grep '^NOT-A-HOLE' "$TMP/vm" || true
	echo
	echo "== VM-ERROR (the filetest did not run: a generator bug)"
	for n in $(awk '$1 == "VM-ERROR" {print $2}' "$TMP/vm"); do echo "VM-ERROR $n: $(grep -m1 -iE 'error|panic' "$TMP/vmerr.$n" || true)"; done
	echo
	echo "== UNSUPPORTED (refused for another reason)"
	grep '^UNSUPPORTED' "$TMP/class" | grep -v ' ctl-' || true
	echo
	echo "== over-strict controls (the tree never leaves; a refused one is a known cost)"
	grep ' ctl-' "$TMP/class"
	echo
	cat <<'COV'
== the hand-written challenger fixtures (testdata/realms) and the catalogue shape covering each
handout: e_ledger                 chal104-alias: b_pkgvar          chal104-anyfield: a_keyed x c_any
chal104c-embed: a_embedval_pkg    chal104c-fieldref: c_fieldref     chal104c-localfn: c_closure_capture, d_local_fnval
chal104c-namedres: b_named_bare   chal104c-pkgiife: d_iife          chal104c-typeswitch: b_typeswitch
chal104d-arrlit: b_keep_arraylit  chal104d-cmp: b_keep_cmp          chal104d-svlit: b_keep_structlit
chal104d-unary: b_keep_unary      chal104e-getstored: c_avltree, d_avl_get   chal104e-iface: d_iface_own
chal104e-itercb: d_iterate_cb     chal104e-mapidx: a_mapkey x b_range_mapkey chal104e-mapkey: a_mapkey_local
chal104e-multiarg: d_multivalue   chal104e-variadic: d_variadic     chal104f-directnode: c_avlnode_ctor, d_node_nocontract
chal104f-ifacelib: d_iface_lib    chal104f-ifacenode: c_avlnode_ctor x d_iface_lib
chal104f-methvalarg: c_methval_unexported x d_* (passed)          chal104f-methvalcall: d_methval_called
chal104f-poslit: a_positional_pkg c104b-callinit: b_pkgvar x d_direct      c104b-closure: c_closure_global
c104b-cond: b_cond                c104b-idfn: d_direct              c104b-keepfield: e_realm_arg
c104b-localslice: a_slice_local   c104b-localstore: e_stored_ledger c104b-localstruct: a_keyed_local
c104b-mapconst: a_mapval          c104b-multi: b_pkgvar_init, b_tuple_call   c104b-ownmethod: d_own_method
c104b-paramset: b_param_store     c104b-slice: a_slice_pkg          c104b-structval: a_structval_pkg
c104b-twotrees: ctl-other_var     c104c-ptrstore: b_ptr_pkgvar      c104c-recvstore, c104d-libfill, handout_store: e_lib_arg
chal-pager: c_pager_ctor          handout_subslice: c_subslice
Outside the tree template (another invariant or more realms; not generated): c104b-methval, chal-initesc*,
chal-owntype, chal-star, chal104-libstore, chal104-methval, curcall, owned, rely_bad, stamp, third*, tinv_ew,
handout_bad, handout_ok, chal104c-strictcb, chal104c-fieldref_ok.
COV
	echo
	echo "== VM runs"
	sort "$TMP/vm"
} > oracle/EXPOSURE_GEN
sed -n '/^generated/,/^over-strict/p' oracle/EXPOSURE_GEN
