#!/bin/sh
# A proof under a contract nothing can satisfy, or after a loop nothing
# reaches, succeeds while meaning nothing -- so "verified" alone is not a
# result. This asks both questions of every contract in testdata.
# vacuous.gno and unreachable.gno are the negatives: they must fail.
# Every VACUOUS, UNREACHABLE, NOT CHECKED or INCONCLUSIVE line is pinned in
# scripts/vacuity.want, as run.want pins failing proofs: unannotated corpus
# code always has some, so the sweep fails on a change, not on their being.
# VACUITY_UPDATE=1 rewrites the pin; read its diff before committing it.
# PART=i/n (part.sh) asks every n-th file.
set -e
cd "$(dirname "$0")/.."
. scripts/part.sh
[ "$parts" = 1 ] || [ "${VACUITY_UPDATE:-0}" = 0 ] || { echo "vacuity: VACUITY_UPDATE needs the whole sweep, not PART" >&2; exit 2; }
Z3FLAG=""
[ -n "$Z3" ] && Z3FLAG="-z3 $Z3"
bad=0
unchecked=0
got=$(mktemp)
others=$(mktemp)
trap 'rm -f "$got" "$others" "$others.want"' EXIT
# A whole/ directory is one package of several files: checked as one below.
FILES=$(find corpus/gno.land -name '*.gno' | grep -v -e '/whole/' -e 'corpus/gno.land/r/gnoland/blog/blog.gno' -e 'corpus/gno.land/r/gnoland/blog/gnoblog.gno' -e 'corpus/gno.land/r/gnoland/blog/util.gno' -e 'corpus/gno.land/r/gnoland/wugnot/wugnot.gno' -e 'corpus/gno.land/r/gov/dao/dao.gno' -e 'corpus/gno.land/r/gov/dao/types.gno' | sort)
WHOLE=$(find corpus/gno.land -type d -name whole | sort)
# ask <limit>: probe $f, giving each backend run that long.
ask() {
  rc=0
  out=$(GNOPROVE_TIMEOUT=$1 ./gnoprove -partial -vacuity $Z3FLAG "$f" 2>&1) || rc=$?
}
for f in testdata/*.gno $FILES $WHOLE; do
  # bad.gno is a file of deliberate failures -- its contracts are meant not
  # to hold, so asking whether they are satisfiable is the wrong question.
  # loops-raw and loops-view are the ones run.sh leaves out because they do
  # not finish; probing them would only rediscover that. f3witness is a
  # soundness negative run.sh gates by -verify, not a vacuity question.
  case "$f" in *vacuous.gno|*unreachable.gno|*bad.gno|*badinvariant.gno|*loops-raw.gno|*loops-view.gno|*f3witness.gno) continue;; esac
  mine || { echo "$f" >> "$others"; continue; }
  ask "${GNOPROVE_TIMEOUT:-10m}"
  # The pin has an answer and this run has none: a slow machine can run out of
  # time (cford32 takes minutes), so ask once more. None twice still fails.
  if echo "$out" | grep -q INCONCLUSIVE && ! grep -qF "$f: INCONCLUSIVE" scripts/vacuity.want; then
    echo "  no answer, asking again with 20m: $f"
    ask 20m
  fi
  found=$(echo "$out" | grep -E "^(VACUOUS|UNREACHABLE|NOT CHECKED|INCONCLUSIVE)" || true)
  [ -n "$found" ] && echo "$found" | sed "s|^|$f: |" >> "$got"
  if [ "$rc" -ne 0 ] && [ -z "$found" ]; then
    echo "$f: $out"
    bad=$((bad + 1))
  fi
  # A probe the backend could not run through is not a pass: it is counted,
  # named, and the tool now exits 1 on it, so it fails the sweep too.
  if echo "$out" | grep -q INCONCLUSIVE; then
    unchecked=$((unchecked + 1))
    echo "  unchecked: $(basename "$f")"
  fi
done
# The negatives, the other way round: they must report. One contract that
# nothing can satisfy, one body that nothing can run to the end.
for neg in testdata/vacuous.gno testdata/unreachable.gno; do
  if ./gnoprove -partial -vacuity $Z3FLAG "$neg" > /dev/null 2>&1; then
    echo "$neg was NOT caught -- the check is not working"
    bad=$((bad + 1))
  fi
done
want=scripts/vacuity.want
# Only other parts' files leave the pin, so a line whose file is gone still shows.
if [ "$parts" != 1 ]; then
  awk 'NR == FNR { o[$0]; next } !(substr($0, 1, index($0, ": ") - 1) in o)' "$others" "$want" > "$others.want"
  want=$others.want
fi
if [ "${VACUITY_UPDATE:-0}" = 1 ]; then
  LC_ALL=C sort "$got" > "$want"
  echo "vacuity: wrote $want ($(wc -l < "$want" | tr -d ' ') lines)"
elif ! LC_ALL=C sort "$got" | diff "$want" - > /dev/null 2>&1; then
  echo "vacuity: differs from scripts/vacuity.want (< pinned, > now):"
  LC_ALL=C sort "$got" | diff "$want" - | grep '^[<>]' || true
  bad=$((bad + 1))
fi
if [ "$bad" -eq 0 ]; then
  echo "vacuity: part $part/$parts, $taken of $turn files: as scripts/vacuity.want pins, both negatives caught, $unchecked file(s) the backend could not run through (not checked is not a pass)"
else
  echo "vacuity: $bad files to look at, $unchecked the backend could not run through"
fi
exit $bad
