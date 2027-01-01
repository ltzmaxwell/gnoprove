#!/bin/sh
# Run every fixture under testdata/realms and every certificate under both
# backends, table their agreement, and write docs/backends.md from the result.
# Full mode holds the prover marker; -from <dir> tables a saved results dir;
# -ci only checks the committed docs.
set -eu
cd "$(dirname "$0")/.."

usage() { echo "usage: sh scripts/check-backends.sh [-ci | -from <dir>]" >&2; exit 2; }

MODE=full
FROM=""
case "${1:-}" in
  -ci) MODE=ci ;;
  -from) MODE=from; FROM="${2:-}"; [ -n "$FROM" ] || usage ;;
  "") MODE=full ;;
  *) usage ;;
esac

if [ "$MODE" = ci ]; then
  grep -q 'check-backends.sh' docs/backends.md
  grep -q 'backend' docs/backends.md
  echo "check-backends.sh -ci: docs/backends.md present"
  exit 0
fi

# Shared table step: read a saved manifest (plus realms/ and certs/ next to
# it) and write docs/backends.md. The cap comes from the manifest header.
write_docs() {
  manifest_dir="$1"
  python3 - "$manifest_dir/manifest.tsv" <<'PY'
import os, re, sys
from collections import Counter, defaultdict

def realm_status(text):
    if "timed out" in text:
        return "timeout"
    if re.search(r"might not hold|might fail", text):
        return "failed"
    if re.search(r"(verified|conditional) [0-9]+ (of [0-9]+ )?functions", text):
        return "verified"
    if "unsupported:" in text:
        return "refused"
    return "none"

def realm_outcome(s, c):
    verdicts = ("verified", "failed")
    if s in verdicts and c in verdicts:
        return "agree" if s == c else "disagree"
    if s in verdicts:
        return "silicon-only"
    if c in verdicts:
        return "carbon-only"
    if s == "timeout" or c == "timeout":
        return "timeout"
    if s == "refused" or c == "refused":
        return "refused"
    return "none"

def cert_classify(s_out, c_out):
    if "usage:" in s_out or "usage:" in c_out:
        return ("none", "", "", "invocation error")
    s_v = ""
    m = re.search(r"reproduced:\s*(\w+)", s_out)
    if m:
        s_v = m.group(1)
    c_v = ""
    if "BACKENDS DISAGREE" in c_out:
        m = re.search(r"silicon:\s*(\w+)\s*--", c_out)
        if m:
            s_v = m.group(1)
        m = re.search(r"carbon:\s*(\w+)\s*--", c_out)
        if m:
            c_v = m.group(1)
    else:
        m = re.search(r"backends agree \(silicon record vs carbon\):\s*(\w+)", c_out)
        if m:
            c_v = m.group(1)
            if not s_v:
                s_v = c_v
        else:
            m = re.search(r"reproduced:\s*(\w+)", c_out)
            if m:
                c_v = m.group(1)
    timed_out = "timed out" in c_out
    if s_v and s_v == c_v:
        return ("agree", s_v, c_v, "")
    if timed_out:
        return ("carbon-timeout", s_v, c_v, "")
    if c_v:
        if s_v:
            return ("carbon-failed", s_v, c_v, "")
        return ("carbon-only", s_v, c_v, "")
    return ("carbon-failed", s_v, c_v, "no carbon verdict")

manifest = sys.argv[1]
base = os.path.dirname(os.path.abspath(manifest))
def read_rel(p):
    if os.path.isabs(p):
        return open(p).read()
    return open(os.path.join(base, p)).read()

cap = "10m default"
rows = defaultdict(dict)
order = []
for line in open(manifest):
    parts = line.rstrip("\n").split("\t")
    if not parts or not parts[0]:
        continue
    if parts[0] == "cap":
        if len(parts) > 1:
            cap = parts[1]
        continue
    if parts[0] not in ("realm", "cert", "skipped"):
        continue
    kind, name, engine, out = parts[0], parts[1], parts[2], parts[3]
    rc = parts[4] if len(parts) > 4 else ""
    key = (kind, name)
    if key not in rows:
        order.append(key)
    rows[key][engine] = (out, rc)

counts = Counter()
rows_out = []
for key in order:
    kind, name = key
    rec = rows[key]
    if kind == "realm":
        s_out = read_rel(rec["silicon"][0])
        c_out = read_rel(rec["carbon"][0])
        s_st = realm_status(s_out)
        c_st = realm_status(c_out)
        st = realm_outcome(s_st, c_st)
        counts[st] += 1
        rows_out.append(("realm", name, st, s_st, c_st))
    else:
        if "skipped" in rec:
            reason = rec["skipped"][0]
            counts["skipped"] += 1
            rows_out.append(("cert", name, "skipped", reason, ""))
            continue
        s_out = read_rel(rec["silicon"][0])
        c_out = read_rel(rec["carbon"][0])
        st, s_v, c_v, reason = cert_classify(s_out, c_out)
        counts[st] += 1
        if st == "none":
            rows_out.append(("cert", name, st, reason, ""))
        else:
            rows_out.append(("cert", name, st, s_v, c_v))

print("backend agreement (silicon vs carbon):")
for b in ("agree", "disagree", "silicon-only", "carbon-only",
          "carbon-timeout", "carbon-failed", "timeout", "refused",
          "none", "skipped"):
    print("  %-14s %d" % (b, counts[b]))
listing = []
for row in rows_out:
    kind, label, st, a, b = row
    if st == "agree":
        continue
    if kind == "cert":
        if st == "skipped" or st == "none":
            listing.append("%-14s %-14s reason=%s" % (st, label, a))
            continue
        listing.append("%-14s %-14s silicon=%s carbon=%s" % (st, label, a, b))
        continue
    listing.append("%-14s %-14s silicon=%s carbon=%s" % (st, label, a, b))

for line in listing:
    print(line)

with open("docs/backends.md", "w") as f:
    f.write("# Backend agreement\n\n")
    f.write("`check-backends.sh` runs every fixture under `testdata/realms` and\n")
    f.write("every certificate under both backends and tables their agreement.\n")
    f.write("The table below is from the last full run, held under the per-run\n")
    f.write("prover cap in force: `GNOPROVE_TIMEOUT` when set, else `10m default`\n")
    f.write("(that run: %s).\n\n" % cap)
    f.write("| outcome | count |\n|---|---:|\n")
    f.write("| agree | %d |\n" % counts["agree"])
    f.write("| disagree | %d |\n" % counts["disagree"])
    f.write("| silicon-only | %d |\n" % counts["silicon-only"])
    f.write("| carbon-only | %d |\n" % counts["carbon-only"])
    f.write("| carbon-timeout | %d |\n" % counts["carbon-timeout"])
    f.write("| carbon-failed | %d |\n" % counts["carbon-failed"])
    f.write("| timeout | %d |\n" % counts["timeout"])
    f.write("| refused | %d |\n" % counts["refused"])
    f.write("| none | %d |\n" % counts["none"])
    f.write("| skipped | %d |\n" % counts["skipped"])
    f.write("\n")
    f.write("Fixtures are one row per directory: `verified` and `failed` are\n")
    f.write("verdicts; `refused` and `none` are no-verdict rows kept apart from\n")
    f.write("`timeout`. Certificates are compared against the Silicon record they\n")
    f.write("carry: `carbon-timeout` and `carbon-failed` are rechecks where\n")
    f.write("Carbon's run did not agree. Every non-agree row is listed below.\n\n")
    for line in listing:
        f.write(line + "\n")
print("wrote docs/backends.md")
PY
}

if [ "$MODE" = from ]; then
  [ -f "$FROM/manifest.tsv" ] || { echo "check-backends.sh: no manifest in $FROM" >&2; exit 2; }
  write_docs "$FROM"
  exit 0
fi

TMP=$(mktemp -d)
held=0
release() { if [ "$held" = 1 ]; then touch /tmp/prover-free; held=0; fi; }
save() {
  [ -s "$TMP/manifest.tsv" ] || return 0
  rm -rf /tmp/check-backends
  mkdir -p /tmp/check-backends
  cp "$TMP/manifest.tsv" /tmp/check-backends/manifest.tsv
  if [ -d "$TMP/realms" ]; then cp -R "$TMP/realms" /tmp/check-backends/realms; fi
  if [ -d "$TMP/certs" ]; then cp -R "$TMP/certs" /tmp/check-backends/certs; fi
}
trap 'release; save; rm -rf "$TMP"' EXIT
trap 'release; exit 130' INT TERM
acquire() {
  until [ -e /tmp/prover-free ] &&
    [ "$(docker ps --filter name=gnoprove- --format '{{.Names}}' | grep -v '^gnoprove-warm-' | grep -c . || true)" = 0 ]; do
    sleep 5
  done
  rm -f /tmp/prover-free
  held=1
}

GP="$TMP/gnoprove"
go build -o "$GP" .
mkdir -p "$TMP/realms" "$TMP/certs"

Z="${GNOPROVE_Z3:-$HOME/.gnoprove/z3}/bin"
CARBON="${GNOPROVE_CARBON_IMAGE:-gnoprove-carbon:v26.08}"
CAP="${GNOPROVE_TIMEOUT:-10m default}"
ZFLAGS=""
[ -z "$Z" ] || ZFLAGS="-z3 $Z"

printf 'cap\t%s\n' "$CAP" > "$TMP/manifest.tsv"

acquire
echo "check-backends: prover held from $(date +%Y-%m-%dT%H:%M:%S) (GNOPROVE_TIMEOUT=$CAP)"
for dir in testdata/realms/*; do
  [ -d "$dir" ] || continue
  name=$(basename "$dir")
  # shellcheck disable=SC2086
  "$GP" -realms "$dir" -verify $ZFLAGS -o "$TMP/vpr-$name-silicon" \
    > "$TMP/realms/$name.silicon.out" 2>&1 || true
  # shellcheck disable=SC2086
  "$GP" -realms "$dir" -verify -backend carbon -image-carbon "$CARBON" $ZFLAGS \
    -o "$TMP/vpr-$name-carbon" > "$TMP/realms/$name.carbon.out" 2>&1 || true
  printf 'realm\t%s\tsilicon\trealms/%s.silicon.out\n' "$name" "$name" >> "$TMP/manifest.tsv"
  printf 'realm\t%s\tcarbon\trealms/%s.carbon.out\n' "$name" "$name" >> "$TMP/manifest.tsv"
done

n=0
for cert in testdata/certs/*.json $(find corpus -name '*.cert.json' | sort); do
  [ -f "$cert" ] || continue
  n=$((n + 1))
  # package.source lists the certificate's sources relative to the root, in order.
  srclist=$(python3 - "$cert" <<'PY'
import json, sys
c = json.load(open(sys.argv[1]))
for s in c.get("package", {}).get("source") or []:
    print(s)
PY
)
  srcs=""
  srcdir=""
  missing=""
  multi=""
  for s in $srclist; do
    [ -n "$s" ] || continue
    if [ -f "$s" ]; then
      srcs="$srcs $s"
      d=$(dirname "$s")
      if [ -z "$srcdir" ]; then srcdir="$d"; fi
      if [ "$d" != "$srcdir" ]; then multi=1; fi
    else
      missing="$missing $s"
    fi
  done
  if [ -n "$missing" ]; then
    printf 'cert\t%s\tskipped\t%s\n' "$(basename "$cert")" "missing source:$missing" >> "$TMP/manifest.tsv"
    continue
  fi
  if [ -z "$srcs" ]; then
    printf 'cert\t%s\tskipped\t%s\n' "$(basename "$cert")" "no package.source" >> "$TMP/manifest.tsv"
    continue
  fi
  if [ -n "$multi" ]; then
    printf 'cert\t%s\tskipped\t%s\n' "$(basename "$cert")" "sources span multiple directories:$srcs" >> "$TMP/manifest.tsv"
    continue
  fi
  # -recheck takes one file or one directory: pass the directory for a
  # multi-source certificate whose sources all live in it, else the file.
  set -- $srcs
  if [ "$#" -gt 1 ]; then srcarg="$srcdir"; else srcarg="$srcs"; fi
  # -speclib: corpus certs were issued with "-speclib=spec" from inside their dir.
  SPEC=""
  if [ -d "$(dirname "$cert")/spec" ]; then
    SPEC="-speclib $(dirname "$cert")/spec"
  fi
  # shellcheck disable=SC2086
  rc=0; "$GP" -recheck "$cert" $ZFLAGS $SPEC $srcarg > "$TMP/certs/$n.silicon.out" 2>&1 || rc=$?
  echo "$rc" > "$TMP/certs/$n.silicon.rc"
  # shellcheck disable=SC2086
  rc=0; "$GP" -recheck "$cert" -backend carbon -image-carbon "$CARBON" $ZFLAGS $SPEC $srcarg \
    > "$TMP/certs/$n.carbon.out" 2>&1 || rc=$?
  echo "$rc" > "$TMP/certs/$n.carbon.rc"
  printf 'cert\t%s\tsilicon\tcerts/%s.silicon.out\tcerts/%s.silicon.rc\n' "$(basename "$cert")" "$n" "$n" >> "$TMP/manifest.tsv"
  printf 'cert\t%s\tcarbon\tcerts/%s.carbon.out\tcerts/%s.carbon.rc\n' "$(basename "$cert")" "$n" "$n" >> "$TMP/manifest.tsv"
done
release
echo "check-backends: prover released at $(date +%Y-%m-%dT%H:%M:%S)"

save

write_docs "$TMP"

