#!/bin/sh
# The premise oracles: every clause a shipped speclib/std/* module assumes,
# restated as running Gno under oracle/<module>/ and executed on the VM.
#
# These models are hand-written, and a wrong one proves FALSE properties --
# the one failure a certificate would launder instead of record. The
# "tested on the VM" side of PREMISES means exactly: this script passes.
#
# An oracle's imports resolve from the pinned tree's examples/, seeded into a
# temporary GNOHOME's pkg/mod, never from the network: a fallback to a chain
# download fails the gate.
set -e
cd "$(dirname "$0")/.."
# Resolve the checkout to an absolute path: each test runs from its own
# directory, where a relative one would point somewhere else.
GNO=$(cd "${GNO:-${GNOROOT:-../gno}}" && pwd)
# The tree must be the pinned one before anything is measured against it
# (unless ALLOW_UPSTREAM_GNO=1 is explicitly set by upstream-compat.yml).
if [ "${ALLOW_UPSTREAM_GNO:-0}" != "1" ]; then
	GNOROOT="$GNO" sh scripts/check-gnoroot.sh
fi
BIN=${GNOBIN:-/tmp/gnoprove-gno}
[ -x "$BIN" ] || go build -C "$GNO" -o "$BIN" ./gnovm/cmd/gno
HOME_=$(mktemp -d)
trap 'rm -rf "$HOME_"' EXIT
# Laid out as a download is: each package's files with its filetests beside
# them, and the marker (its package address) that says it is already there.
python3 -I - "$GNO/examples" "$HOME_/pkg/mod" <<'PY'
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
    for x in [3, 0, 7] + out + [0] * 6:  # "g": hrp expanded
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
for dir in oracle/*/; do
	m=$(basename "$dir")
	[ "$m" = realms ] && continue
	out=$(cd "$dir" && GNOHOME="$HOME_" GNOROOT="$GNO" "$BIN" test . 2>&1) ||
		{ echo "$out" >&2; echo "$m oracle: FAIL" >&2; exit 1; }
	case "$out" in *downloading*) echo "$out" >&2; echo "$m oracle: FAIL (an import fell back to a download)" >&2; exit 1 ;; esac
	echo "$m oracle: the model's clauses hold on the VM"
done
# A flag row must be able to fail (T307b fixture 5): Add64p flagged plain
# `nopanic` is false on the VM, so its twin row must make `gno test` fail.
twin="$HOME_/twin-overflow"
cp -R oracle/overflow "$twin"
python3 -I - "$twin/flags_test.gno" <<'PY'
import sys
p = sys.argv[1]; s = open(p).read()
head = "if panics(func() { overflow.Add64p(a, b) }) == ("
i = s.index(head); j = s.index(" {\n", i)
open(p, "w").write(s[:i] + "if panics(func() { overflow.Add64p(a, b) })" + s[j:])
PY
if (cd "$twin" && GNOHOME="$HOME_" GNOROOT="$GNO" "$BIN" test . >/dev/null 2>&1); then
	echo "overflow twin: a plain nopanic flag on Add64p passed the VM" >&2; exit 1
fi
echo "overflow twin: a plain nopanic flag on Add64p fails on the VM"
# The realm gaps (oracle/REALMS_GAP): a gnowork.toml workspace whose
# filetests print the proved claim false after the foreign action.
# The node test runs in the gno tree's integration harness; its fixtures must be ours.
for sec in v a; do
	awk -v s="-- $sec/$sec.gno --" '$0 == s {on=1; next} /^-- .* --$/ {on=0} on' oracle/realms/handout/handout_twotx.txtar |
		cmp -s - "testdata/realms/handout/$sec.gno" || { echo "handout_twotx.txtar: $sec/$sec.gno is not testdata/realms/handout/$sec.gno" >&2; exit 1; }
done
for dir in oracle/realms/*/; do
	d=${dir%/}
	out=$(cd oracle/realms && GNOHOME="$HOME_" GNOROOT="$GNO" "$BIN" test "./$(basename "$d")/" 2>&1) ||
		{ echo "$out" >&2; echo "$d oracle: FAIL" >&2; exit 1; }
	case "$out" in *downloading*) echo "$out" >&2; echo "$d oracle: FAIL (an import fell back to a download)" >&2; exit 1 ;; esac
	echo "$d oracle: the VM breaks the claim gnoprove proves (the gap holds)"
done
