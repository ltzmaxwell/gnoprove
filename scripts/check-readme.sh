#!/bin/sh
# Every number in README.md, docs/details.md ("Where it stands"), and
# docs/wave-tiers.md must match the scripts and artifacts that derive it.
# Set README_FILE=/path/to/copy or DETAILS_FILE=/path/to/copy to test drift detection.
set -e
cd "$(dirname "$0")/.."
GNO=$(cd "${GNO:-${GNOROOT:-../gno}}" && pwd)
export GNOROOT="$GNO"
# The tree must be the pinned one before anything is measured against it.
GNOROOT="$GNO" sh scripts/check-gnoroot.sh
TMP=$(mktemp -d)
trap 'rm -rf "$TMP"' EXIT
BIN="${GNOPROVE_BIN:-$TMP/gnoprove-readme-check}"
if [ ! -x "$BIN" ]; then
	go build -o "$BIN" .
fi

fail=0
bad() { echo "FAIL: $*"; fail=1; }

# ---------------------------------------------------------------------------
# Part 1: docs/details.md ("Where it stands")
# ---------------------------------------------------------------------------
DETAILS_TARGET="${DETAILS_FILE:-docs/details.md}"
if [ "${CHECK_README_ONLY:-0}" != "1" ]; then
OUT="$TMP/report.out"
if [ -n "${REPORT_FILE:-}" ] && [ -s "$REPORT_FILE" ]; then
	cp "$REPORT_FILE" "$OUT"
else
	"$BIN" -report "$GNO/examples/gno.land/p,$GNO/examples/gno.land/r,$GNO/gnovm/stdlibs" > "$OUT" 2>&1
	if [ -n "${REPORT_FILE:-}" ]; then
		cp "$OUT" "$REPORT_FILE"
	fi
fi
awk '/^## Where it stands/{on=1;next} on&&/^## /{exit} on' "$DETAILS_TARGET" > "$OUT.sec"
awk '/^```/{n++;next} n==1' "$OUT.sec" > "$OUT.block"
[ -s "$OUT.block" ] || { echo "FAIL: no table under \"## Where it stands\""; exit 1; }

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
	bad "front-end rows in docs/details.md differ from -report (- details.md, + tool):"; cat "$OUT.diff"
fi

# The corpus commit the prose names is the one every corpus was measured at.
corpus=$(grep '^Front-end rows' "$OUT.sec" | sed -n 's/.*corpus `\([0-9a-f]*\)`.*/\1/p')
[ -n "$corpus" ] || bad "no \"Front-end rows ... corpus \`<commit>\`\" line in docs/details.md"
while read -r _ i got; do
	echo "corpus $i at $got"
	[ "$got" = "$corpus" ] || bad "corpus $i is at $got, docs/details.md says $corpus"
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
[ -n "$stamp" ] || bad "no \"Backend rows are stamped \`<commit>\`\" line in docs/details.md"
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
for lab in 'files checked' 'functions well-formed' 'verifies' 'fails for want of specs' 'ill-typed' 'parse error' 'backend fault' 'internal fault'; do
	grep -q "^  $lab.* \`[0-9a-f]*\`\$" "$OUT.block" || bad "backend row \"$lab\" missing or unstamped"
done

# Every file checked at the backend stamp lands in exactly one verdict row.
awk '
	/^  files checked / { for (i = 1; i <= 3; i++) t[i] = $(NF - 4 + i); next }
	/^  (verifies|fails for want of specs|ill-typed|parse error|backend fault|internal fault)/ {
		for (i = 1; i <= 3; i++) { n = $(NF - 4 + i); if (n ~ /^[0-9]+$/) v[i] += n }
	}
	END {
		split("p r stdlibs", nm, " ")
		for (i = 1; i <= 3; i++)
			if (v[i] != t[i])
				printf "%s: verdict rows sum to %d, %d files checked at stamp\n", nm[i], v[i], t[i]
	}
' "$OUT.block" > "$OUT.sum"
[ -s "$OUT.sum" ] && { bad "backend rows in docs/details.md do not account for every translated file:"; cat "$OUT.sum"; }

# Check docs/details.md filetests summary line against oracle/FILETESTS.
ft_agree=$(sed -n 's/^agree: \([0-9]* of [0-9]* scored\)$/\1/p' oracle/FILETESTS | head -1)
ft_dis=$(sed -n 's/^disagree: \([0-9]*\) .*/\1/p' oracle/FILETESTS | head -1)
ft_other=$(sed -n 's/^other: \([0-9]*\)$/\1/p' oracle/FILETESTS | head -1)
ft_rows=$(sed -n 's/^rows: \([0-9]*\) (\([0-9]*\) distinct files.*/\1 rows (\2 distinct files)/p' oracle/FILETESTS | head -1)
ft_want="agree $ft_agree, disagree $ft_dis, other $ft_other   of $ft_rows"
if ! grep -qF "$ft_want" "$OUT.sec"; then
	bad "docs/details.md filetests line disagrees with oracle/FILETESTS (want: $ft_want)"
fi
fi

# ---------------------------------------------------------------------------
# Part 2: README.md and docs/wave-tiers.md — every number derived by scripts
# ---------------------------------------------------------------------------
README_TARGET="${README_FILE:-README.md}"
AUDIT_OUT="$TMP/audit_tiers.md"
go run scripts/audit_tiers.go -md > "$AUDIT_OUT"
SPECLIST_N=$("$BIN" -speclist | wc -l | tr -d ' ')
REALM_ORACLES_N=$(find oracle/realms -mindepth 1 -maxdepth 1 -type d | wc -l | tr -d ' ')

python3 - "$README_TARGET" "$AUDIT_OUT" "$SPECLIST_N" "$REALM_ORACLES_N" <<'PY' || fail=1
import glob, json, os, re, sys

readme_path, audit_path, speclist_n, realm_oracles_n = sys.argv[1], sys.argv[2], int(sys.argv[3]), int(sys.argv[4])
readme = open(readme_path).read()
audit = open(audit_path).read()
bad = 0

def err(msg):
    global bad
    print(f"FAIL: {msg}")
    bad = 1

# 1. Parse scripts/audit_tiers.go output for Waves 1..7.
wave_rows = {}
pkg_stats = {}
tier_counts = {1: 0, 2: 0, 3: 0}
tot_src = tot_ann = tot_func = tot_frame = tot_true = tot_clauses = tot_p = tot_r = 0
in_waves = False
for line in audit.splitlines():
    if line.startswith("### Waves 1"):
        in_waves = True
        continue
    if line.startswith("### GnoSwap"):
        in_waves = False
        continue
    if not in_waves or not line.startswith("| wave"):
        continue
    cols = [c.strip() for c in line.strip("|").split("|")]
    w = int(cols[0].replace("wave", ""))
    pkg = cols[1].strip("`")
    src, ann, func_n, frame_n, true_n, clauses = map(int, cols[2:8])
    tier = int(re.search(r"Tier (\d)", cols[8]).group(1))
    pkg_stats[pkg] = {"src": src, "ann": ann, "func": func_n, "frame": frame_n, "true": true_n, "tier": tier}
    tier_counts[tier] += 1
    is_p = pkg.startswith("p/")
    d = wave_rows.setdefault(w, {"targets": 0, "p": 0, "r": 0, "src": 0, "ann": 0})
    d["targets"] += 1
    d["p" if is_p else "r"] += 1
    d["src"] += src
    d["ann"] += ann
    tot_src += src; tot_ann += ann; tot_func += func_n
    tot_frame += frame_n; tot_true += true_n; tot_clauses += clauses
    if is_p:
        tot_p += 1
    else:
        tot_r += 1

tot_pkgs = tot_p + tot_r

# Derive Viper methods per wave and per package directly from examples/waveN/REPORT.md.
wave_viper = {}
pkg_viper = {}
for w in sorted(wave_rows):
    rep = open(f"examples/wave{w}/REPORT.md").read()
    vm = 0
    for line in rep.splitlines():
        if line.startswith("| `"):
            cols = [c.strip() for c in line.strip("|").split("|")]
            p_name = cols[0].strip("`")
            n_vm = int(cols[2])
            pkg_viper[p_name] = n_vm
            vm += n_vm
    wave_viper[w] = vm
tot_viper = sum(wave_viper.values())

# Check README corpus attribution + Overview & Wave 1..7 headline counts.
if "examples/gno.land/{p,r}" not in readme:
    err(f"{readme_path}: missing corpus attribution `examples/gno.land/{{p,r}}`")

want_overview = f"**{speclist_n} GnoVM-oracle-verified specification modules** (`speclib/`)"
if want_overview not in readme:
    err(f"{readme_path}: Overview module count disagrees with -speclist (want: {want_overview})")

want_wave_ov = (
    f"across {tot_pkgs} unmodified upstream `gnolang/gno` packages & realms "
    f"(`examples/gno.land/{{p,r}}` at `GNO_COMMIT`: {tot_ann} annotated / {tot_src} source functions / {tot_viper} Viper methods — "
    f"mechanically audited into {tier_counts[1]} Tier 1, {tier_counts[2]} Tier 2, and {tier_counts[3]} Tier 3 suites"
)
if want_wave_ov not in readme:
    err(f"{readme_path}: Overview wave summary disagrees with scripts/audit_tiers.go + REPORT.md (want: {want_wave_ov})")

want_hdr = f"## Verified Upstream `gnolang/gno` Corpus (`examples/gno.land/{{p,r}}`) — {tot_pkgs} Packages & Realms ({tot_ann} Annotated / {tot_src} Source Functions / {tot_viper} Viper Methods)"
if want_hdr not in readme:
    err(f"{readme_path}: Wave section heading disagrees with audit_tiers.go + REPORT.md (want: {want_hdr})")

for t, label in [(1, "Tier 1 — Functional / Conservation / Access-Control"),
                 (2, "Tier 2 — Mixed, Shape, Nil-Safety, Bounds & Framing"),
                 (3, "Tier 3 — Smoke / `ensures true`")]:
    tok = f"**{label} ({tier_counts[t]} pkgs):**"
    if tok not in readme:
        err(f"{readme_path}: missing or drifted tier count {tok}")

want_t3_detail = f"`{tot_true}` of `{tot_ann}` annotated functions across all {tot_pkgs} specs carry only `ensures true`; total across all {tot_ann} annotated functions: `{tot_func}` functional, `{tot_frame}` framing/shape-only, `{tot_true}` `ensures true`, spanning `{tot_clauses}` `ensures` clauses"
if want_t3_detail not in readme:
    err(f"{readme_path}: Tier 3 breakdown disagrees with audit_tiers.go (want: {want_t3_detail})")

# Check every row of the Wave 1..7 table in README.md.
for w in range(1, 8):
    d = wave_rows[w]
    pat = rf"\| \[Wave {w}\]\(examples/wave{w}/README\.md\) \| {d['targets']} \| {d['p']} \| {d['r']} \| {d['src']} \({d['ann']}\) \| {wave_viper[w]} \|"
    if not re.search(pat, readme):
        err(f"{readme_path}: Wave {w} table row disagrees with audit_tiers.go + REPORT.md (want {d['targets']} | {d['p']} | {d['r']} | {d['src']} ({d['ann']}) | {wave_viper[w]})")

tot_pat = rf"\| \*\*Total\*\* \| \*\*{tot_pkgs}\*\* \| \*\*{tot_p}\*\* \| \*\*{tot_r}\*\* \| \*\*{tot_src} \({tot_ann}\)\*\* \| \*\*{tot_viper}\*\* \| \*\*{tier_counts[1]} Tier 1 · {tier_counts[2]} Tier 2 · {tier_counts[3]} Tier 3\*\*"
if not re.search(tot_pat, readme):
    err(f"{readme_path}: Wave Total row disagrees with audit_tiers.go + REPORT.md")

# Check inline per-package highlight counts in README.md.
for tok in (
    f"`p/nt/fixed/v0` ({pkg_stats['p/nt/fixed/v0']['func']} functional + {pkg_stats['p/nt/fixed/v0']['true']} `ensures true` helpers)",
    f"**`p/nt/grc20/v0`** ({pkg_stats['p/nt/grc20/v0']['src']} source / {pkg_viper['p/nt/grc20/v0']} Viper methods",
    f"**`r/sys/namereg/v0`** ({pkg_stats['r/sys/namereg/v0']['src']} source / {pkg_stats['r/sys/namereg/v0']['ann']} ann",
    f"**`p/onbloc/int256/v0`** ({pkg_stats['p/onbloc/int256/v0']['src']} source",
    f"**`r/gnoland/blog`** ({pkg_stats['r/gnoland/blog']['src']} source",
):
    if tok not in readme:
        err(f"{readme_path}: inline highlight count drifted (want substring: {tok})")

# 2. Check Lean 4 public theorem counts in examples/lean-spike/*.lean.
for fname in ("Interrealm6495.lean", "InterrealmV3_6580.lean", "OriginSendBankerPin.lean"):
    src = open(os.path.join("examples/lean-spike", fname)).read()
    nthm = sum(1 for l in src.splitlines() if l.startswith("theorem "))
    if f"[`{fname}`](examples/lean-spike/{fname})" not in readme or f"({nthm} theorems" not in readme:
        err(f"{readme_path}: Lean theorem count for {fname} disagrees with source (derived {nthm} public theorems)")

# 3. Check Six Golden Mutation Suites counts against docs/golden/*/certificate.json + broken_*.
golden_specs = [
    ("avl", "avl", "docs/golden/avl", False),
    ("grc20", "grc20", "docs/golden/grc20", False),
    ("grc721", "grc721", "docs/golden/grc721", False),
    ("ownable", "ownable", "docs/golden/ownable", False),
    ("escrow", "caught", "docs/golden/caught", False),
    ("crossrealm", "crossrealm", "docs/golden/crossrealm", True),
]
for label, subdir, path, is_dir in golden_specs:
    cert = json.load(open(os.path.join(path, "certificate.json")))
    proved = len(cert["result"]["proved"])
    total = proved + len(cert["result"].get("notCovered", []))
    if is_dir:
        broken = len([x for x in os.listdir(path) if x.startswith("broken_") and os.path.isdir(os.path.join(path, x))])
    else:
        broken = len(glob.glob(os.path.join(path, "broken_*.gno")))
    row_re = rf"\| \[{label}\]\(docs/golden/{subdir}/README\.md\) \| [^|]*\({proved} of {total}[^)]*\) \| {broken} \|"
    if not re.search(row_re, readme):
        err(f"{readme_path}: golden table row `{label}` disagrees with {path}/certificate.json ({proved} of {total}) and broken copies ({broken})")

# 4. Check Notes section: shipped speclib/ count and oracle/realms/ count.
notes_tok = f"all **{speclist_n}** shipped modules under `speclib/` are tested on the real GnoVM via `scripts/check-premises.sh`, alongside **{realm_oracles_n}** realm-soundness challenge oracles under `oracle/realms/`"
if notes_tok not in readme:
    err(f"{readme_path}: Notes speclib/oracle counts disagree (want {speclist_n} modules, {realm_oracles_n} realm oracles)")

# 5. Check docs/wave-tiers.md summary lines against audit_tiers.go.
wt = open("docs/wave-tiers.md").read()
wt_w = f"**{tot_src} source `func`/method declarations** across the {tot_pkgs} target packages (`{tot_ann}` explicitly annotated"
if wt_w not in wt:
    err(f"docs/wave-tiers.md: Wave 1-7 summary disagrees with audit_tiers.go (want {tot_src} source, {tot_ann} annotated)")
wt_w2 = f"Across the **{tot_ann} annotated functions** (**{tot_clauses} `ensures` clauses**): **{tot_func} functional**, **{tot_frame} framing/shape-only**, and **{tot_true} `ensures true`**."
if wt_w2 not in wt:
    err(f"docs/wave-tiers.md: Wave 1-7 clause breakdown disagrees with audit_tiers.go (want: {wt_w2})")

if bad == 0:
    print(f"README.md verified: {speclist_n} speclib modules, {realm_oracles_n} realm oracles, {tot_pkgs} wave pkgs ({tot_src} src / {tot_ann} ann / {tot_viper} Viper, {tier_counts[1]}/{tier_counts[2]}/{tier_counts[3]} tiers), 3 Lean suites, 6 golden suites.")
sys.exit(1 if bad else 0)
PY

[ "$fail" = 0 ] && echo "README matches." || exit 1
