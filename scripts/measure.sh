#!/bin/sh
# The corpus measure, over BOTH halves of examples/gno.land.
#
# p/ is the libraries and r/ is the realms, and for this project's whole
# life every figure it quoted came from p/ alone while r/ -- 58 packages,
# the code a chain reader actually cares about -- had never been measured.
# The first run that did it found three faults that cost whole files.
#
# Takes a couple of hours with -check. One prover at a time: Silicon wants
# up to 6GB of this machine's 7.75GB, so the two roots run in sequence.
set -e
cd "$(dirname "$0")/.."
GNO=$(cd "${GNO:-${GNOROOT:-../gno}}" && pwd)
# The Z3 get-z3.sh fetched, if any: the image's 4.16 crashes on some files.
Z3BIN=${GNOPROVE_Z3:-$HOME/.gnoprove/z3}/bin
[ -x "$Z3BIN/z3" ] || Z3BIN=
echo "measure: z3 ${Z3BIN:-from the gobra image}" >&2
go build -o /tmp/gnoprove-measure .
# stdlibs is where the premises live: `strings`, `std`, `chain` are what
# every package in both columns calls into, and every proof touching one
# rests on a stub written by hand here. It had never been measured.
# quarantined does not build, but a call to nothing is a tool fault wherever
# it comes from: its own block, outside the README's three columns.
# The per-file limit counts awake time; an idle-sleeping laptop held m11 on
# one file for 3h40, so keep the machine awake while the measure runs.
export GNOPROVE_TIMEOUT="${GNOPROVE_TIMEOUT:-10m}"
echo "GNOPROVE_TIMEOUT=$GNOPROVE_TIMEOUT per file"
AWAKE=
command -v caffeinate >/dev/null 2>&1 && AWAKE="caffeinate -i"
exec $AWAKE /tmp/gnoprove-measure ${Z3BIN:+-z3 "$Z3BIN"} -report \
  "$GNO/examples/gno.land/p,$GNO/examples/gno.land/r,$GNO/gnovm/stdlibs,$GNO/examples/quarantined" "$@"
