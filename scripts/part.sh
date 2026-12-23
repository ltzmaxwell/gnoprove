# Sourced by the long sweeps. PART=i/n takes every n-th item, starting at the
# i-th, so n machines share one sweep; unset, every item is taken.
part=${PART:-1/1}
parts=${part#*/} part=${part%%/*}
case "$part/$parts" in "${PART:-1/1}") ;; *) parts= ;; esac
case "$part$parts" in *[!0-9]*) parts= ;; esac
[ -n "$part" ] && [ -n "$parts" ] || { echo "PART=$PART: want i/n" >&2; exit 2; }
[ "$part" -ge 1 ] && [ "$part" -le "$parts" ] || { echo "PART=$PART: want 1 <= i <= n" >&2; exit 2; }
turn=0 taken=0
# mine: is the next item this part's? Call it once per item.
mine() {
	turn=$((turn + 1))
	[ $((turn % parts)) -eq $((part % parts)) ] || return 1
	taken=$((taken + 1))
}
