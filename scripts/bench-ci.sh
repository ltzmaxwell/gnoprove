#!/usr/bin/env bash
# Measure real wall-clock time and peak Docker prover memory (Silicon + Z3)
# across flagship gnoprove targets (one prover at a time, cold -no-cache).
#
# Usage:
#   GNOROOT=/path/to/gno [GNOSWAP=/path/to/gnoswap] [AIB_REALMS=/path/to/gno-realms] \
#     bash scripts/bench-ci.sh [--only ownable] [--out bench.md]
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT"

ONLY=""
OUT=""
while [ $# -gt 0 ]; do
	case "$1" in
	--only) ONLY="$2"; shift 2 ;;
	--out)  OUT="$2"; shift 2 ;;
	*) echo "unknown arg: $1" >&2; exit 2 ;;
	esac
done

GNO="${GNOROOT:-../gno}"
if [ ! -d "$GNO/gnovm/stdlibs" ]; then
	echo "bench-ci.sh: set GNOROOT to a gnolang/gno checkout" >&2
	exit 2
fi
GNO="$(cd "$GNO" && pwd)"
export GNOROOT="$GNO"

TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT

BIN="${GNOPROVE_BIN:-$TMP/gnoprove-bench}"
if [ ! -x "$BIN" ]; then
	go build -o "$BIN" .
fi

# Ensure pinned Z3 is installed if get-z3.sh is available.
Z3DIR="${GNOPROVE_Z3:-$HOME/.gnoprove/z3}"
if [ ! -x "$Z3DIR/bin/z3" ] && [ -f "$ROOT/get-z3.sh" ]; then
	sh "$ROOT/get-z3.sh" >&2
fi

VER_OUT="$("$BIN" -version)"
SILICON_IMG="$(printf '%s\n' "$VER_OUT" | sed -n 's/^image //p')"
Z3_VER="$(printf '%s\n' "$VER_OUT" | sed -n 's/^z3 //p')"
GP_VER="$(printf '%s\n' "$VER_OUT" | head -n 1)"
COMMIT="$(git rev-parse --short HEAD)"

# Machine hardware summary (Linux & macOS).
OS_STR="$(uname -srm)"
if [ "$(uname -s)" = "Linux" ]; then
	CPU_CORES="$(nproc)"
	CPU_MODEL="$(awk -F: '/model name/{gsub(/^ +/,"",$2); print $2; exit}' /proc/cpuinfo || echo unknown)"
	RAM_TOTAL="$(awk '/MemTotal/{printf "%.1f GiB", $2/1048576}' /proc/meminfo)"
else
	CPU_CORES="$(sysctl -n hw.ncpu)"
	CPU_MODEL="$(sysctl -n machdep.cpu.brand_string 2>/dev/null || echo AppleSilicon)"
	RAM_TOTAL="$(sysctl -n hw.memsize | awk '{printf "%.1f GiB", $1/1073741824}')"
fi
DOCKER_VER="$(docker version --format '{{.Server.Version}}' 2>/dev/null || echo unknown)"

# Measure image pull time separately (0s when already cached).
PULL_STATUS="cached"
PULL_SECS="0.0"
if ! docker image inspect "$SILICON_IMG" >/dev/null 2>&1; then
	PULL_STATUS="cold pull"
	PULL_SECS="$(python3 -c '
import subprocess, sys, time
t0 = time.monotonic()
subprocess.run(["docker", "pull", "-q", sys.argv[1]], stdout=subprocess.DEVNULL, check=True)
print(f"{time.monotonic()-t0:.1f}")
' "$SILICON_IMG")"
fi

# Run one target while sampling peak Docker container memory (MiB) every 0.5s.
# Prints a single Markdown table row to stdout.
bench_one() {
	local id="$1"
	local label="$2"
	local mode="$3"
	shift 3

	if [ -n "$ONLY" ] && [ "$ONLY" != "$id" ]; then
		return 0
	fi

	local log="$TMP/${id}.log"
	local memfile="$TMP/${id}.mem"
	echo "0" > "$memfile"

	# Background sampler reads current MemUsage of any active gnoprove-* container.
	(
		peak=0
		while true; do
			# docker stats MemUsage looks like "1.23GiB / 15.6GiB" or "512MiB / 15.6GiB"
			line="$(docker stats --no-stream --format '{{.Name}} {{.MemUsage}}' 2>/dev/null | grep '^gnoprove-' || true)"
			if [ -n "$line" ]; then
				mib="$(python3 -c '
import re, sys
s = sys.argv[1]
tot = 0.0
for m in re.finditer(r"([0-9]+(?:\.[0-9]+)?)\s*(KiB|MiB|GiB|kB|MB|GB)\s*/", s):
    v = float(m.group(1))
    u = m.group(2)
    if u in ("GiB", "GB"): v *= 1024.0
    elif u in ("KiB", "kB"): v /= 1024.0
    tot += v
print(int(round(tot)))
' "$line" 2>/dev/null || echo 0)"
				if [ "${mib:-0}" -gt "$peak" ]; then
					peak="$mib"
					echo "$peak" > "$memfile"
				fi
			fi
			sleep 0.2
		done
	) &
	local sampler=$!

	local t0 t1 rc wall
	t0="$(python3 -c 'import time; print(f"{time.monotonic():.3f}")')"
	set +e
	"$BIN" -verify -vacuity -no-cache -o "$TMP/${id}.vpr" "$@" >"$log" 2>&1
	rc=$?
	set -e
	t1="$(python3 -c 'import time; print(f"{time.monotonic():.3f}")')"

	kill "$sampler" 2>/dev/null || true
	wait "$sampler" 2>/dev/null || true

	wall="$(python3 -c "print(f'{float(\"$t1\")-float(\"$t0\"):.1f}s')")"
	local peak_mib
	peak_mib="$(cat "$memfile")"
	local peak_str
	if [ "$peak_mib" -ge 1024 ]; then
		peak_str="$(python3 -c "print(f'{int(\"$peak_mib\")/1024.0:.2f} GiB')")"
	else
		peak_str="${peak_mib} MiB"
	fi

	local verdict
	verdict="$(grep -E '^(verified|conditional) [0-9]+' "$log" | tail -n 1 || true)"
	if [ "$rc" != "0" ] || [ -z "$verdict" ]; then
		echo "bench-ci.sh: FAIL on $id (exit=$rc):" >&2
		tail -n 30 "$log" >&2
		exit 1
	fi
	local vpr_lines
	vpr_lines="$(wc -l < "$TMP/${id}.vpr" | tr -d ' ')"

	printf '| `%s` | %s | `%s` | %s | %s | %s |\n' \
		"$label" "$mode" "$verdict" "$vpr_lines" "$wall" "$peak_str"
}

REPORT="$TMP/report.md"
{
	echo "# gnoprove CI Speed & Memory Baseline"
	echo ""
	echo "- **Date (UTC):** $(date -u '+%Y-%m-%d %H:%M UTC')"
	echo "- **Commit:** \`$COMMIT\` (\`$GP_VER\`)"
	echo "- **Host:** \`$OS_STR\` · $CPU_CORES vCPU ($CPU_MODEL) · $RAM_TOTAL RAM · Docker $DOCKER_VER"
	echo "- **Solver:** \`$SILICON_IMG\` · Z3 \`$Z3_VER\` (image pull: ${PULL_SECS}s, ${PULL_STATUS})"
	echo "- **Method:** Cold runs (\`-no-cache\`), one prover container at a time, \`-verify -vacuity\`; peak memory sampled continuously from Docker container cgroup stats (\`docker stats\`)."
	echo ""
	echo "| Target | Flags | Verdict | Viper lines | Wall time (cold) | Peak container RAM |"
	echo "| --- | --- | --- | ---: | ---: | ---: |"

	bench_one "ownable" "docs/golden/ownable/ownable.gno" "inline" \
		"docs/golden/ownable/ownable.gno"

	bench_one "grc20_golden" "docs/golden/grc20/grc20.gno" "inline" \
		"docs/golden/grc20/grc20.gno"

	bench_one "avl_golden" "docs/golden/avl/avl.gno" "inline" \
		"docs/golden/avl/avl.gno"

	bench_one "ownable2step_upstream" "gno.land/p/nt/ownable2step/v0 (upstream)" "-spec -strict-ai" \
		-strict-ai -spec "examples/wave1/specs/ownable2step.spec.gno" \
		"$GNO/examples/gno.land/p/nt/ownable2step/v0"

	if [ -n "${GNOSWAP:-}" ] && [ -d "${GNOSWAP}/contract/p/gnoswap/rbac/v1" ]; then
		bench_one "gnoswap_rbac" "gnoswap p/gnoswap/rbac/v1" "-spec -strict-ai" \
			-strict-ai -spec "examples/pilot-prs/gnoswap/specs/gnoprove/p_rbac_v1.spec.gno" \
			"${GNOSWAP}/contract/p/gnoswap/rbac/v1"
	fi

	if [ -n "${AIB_REALMS:-}" ] && [ -d "${AIB_REALMS}/gno.land/p/aib/authority/v0" ]; then
		bench_one "aib_authority" "gno-realms p/aib/authority/v0" "-spec -speclib" \
			-speclib "examples/pilot-prs/aib-ibc/specs/gnoprove/speclib" \
			-spec "examples/pilot-prs/aib-ibc/specs/gnoprove/p_authority_v0.spec.gno" \
			"${AIB_REALMS}/gno.land/p/aib/authority/v0"

		bench_one "aib_core_admin" "gno-realms r/aib/ibc/core/admin.gno" "-spec -speclib" \
			-speclib "examples/pilot-prs/aib-ibc/specs/gnoprove/speclib" \
			-spec "examples/pilot-prs/aib-ibc/specs/gnoprove/r_core_admin.spec.gno" \
			"${AIB_REALMS}/gno.land/r/aib/ibc/core/admin.gno"
	fi
} > "$REPORT"

cat "$REPORT"
if [ -n "$OUT" ]; then
	cp "$REPORT" "$OUT"
fi
