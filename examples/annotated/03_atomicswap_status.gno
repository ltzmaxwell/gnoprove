// Excerpt from gno.land/r/demo/defi/atomicswap/swap.gno (Swap.Status & TimeRemaining).
//
// Bug: TimeRemaining() clamps negative durations to 0, so `s.TimeRemaining() < 0`
// in Status() is provably unreachable dead code. Expired swaps return "active"
// instead of "expired".
//
// Run:
//   gnoprove -verify -vacuity examples/annotated/03_atomicswap_status.gno
package atomicswap_showcase

import "time"

type Swap struct {
	timelock time.Time
	claimed  bool
	refunded bool
}

// Verbatim TimeRemaining() from gno.land/r/demo/defi/atomicswap/swap.gno:88-94.
// @ ensures result >= 0
func (s Swap) TimeRemaining() time.Duration {
	remaining := time.Until(s.timelock)
	if remaining < 0 {
		return 0
	}
	return remaining
}

// Verbatim Status() from gno.land/r/demo/defi/atomicswap/swap.gno:74-86.
// Silicon proves BOTH `assert false` in the "expired" branch AND `result != "expired"`,
// confirming "expired" can never be returned.
// @ ensures result != "expired"
func (s Swap) StatusBuggy() string {
	switch {
	case s.refunded:
		return "refunded"
	case s.claimed:
		return "claimed"
	case s.TimeRemaining() < 0:
		// @ assert false
		return "expired"
	default:
		return "active"
	}
}

// Fixed Status(): check `s.TimeRemaining() == 0` instead of `< 0`.
// Proving `result != "expired"` now FAILS on Silicon because "expired" is reachable.
// @ ensures result != "expired"
func (s Swap) StatusFixed() string {
	switch {
	case s.refunded:
		return "refunded"
	case s.claimed:
		return "claimed"
	case s.TimeRemaining() == 0:
		return "expired"
	default:
		return "active"
	}
}
