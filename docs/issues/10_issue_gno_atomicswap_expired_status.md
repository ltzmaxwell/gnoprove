# Issue: `r/demo/defi/atomicswap`: `Status()` never returns `"expired"`; `Claim` works after the deadline, unlike the doc

**Target:** `gnolang/gno` (distinct from `gno-fixes` #449, the double payout)
**Severity:** Low
**Checked:** 2026-12-04, live result and gnoprove output below reproduced on master `4c8ca191a`.

---

### Summary
1. **Dead branch.** In `examples/gno.land/r/demo/defi/atomicswap/swap.gno`, `TimeRemaining()` clamps negative durations to `0`, so `case s.TimeRemaining() < 0:` in `Status()` can never match. On master, a swap whose timelock passed an hour ago reports `remaining: 0s status: active`.
2. **Doc mismatch.** `Claim` does not check the timelock, while the package doc (`atomicswap.gno`) says Bob claims "before the timelock expires". After expiry, both `Claim` and `Refund` succeed, whichever comes first. That is common HTLC behaviour, but the doc should say so, or `Claim` should check `time.Now().Before(s.timelock)`.

### Showcase (`gnoprove -verify -vacuity`)
```go
type Swap struct {
	claimed, refunded bool
	until             int64 // time.Until(s.timelock)
}

//@ ensures (s.until < 0 ==> result == 0) && (s.until >= 0 ==> result == s.until)
func (s Swap) TimeRemaining() int64 {
	if s.until < 0 {
		return 0
	}
	return s.until
}

//@ requires !s.claimed && !s.refunded && s.until < 0
//@ ensures  result == "expired"
func (s Swap) Status() string {
	switch {
	case s.refunded:
		return "refunded"
	case s.claimed:
		return "claimed"
	case s.TimeRemaining() < 0:
		return "expired"
	default:
		return "active"
	}
}
```
```text
in Swap_Status: [0] Postcondition of Swap_Status might not hold. Assertion result == Seq(101, 120, 112, 105, 114, 101, 100) might not hold.   # Seq(...) is "expired"
```
With `case s.until < 0:` (in the real code: `case time.Now().After(s.timelock):`): `verified 2 functions`, no vacuity.

### Suggested fix
- `Status()`: test `time.Now().After(s.timelock)` instead of `s.TimeRemaining() < 0`.
- `Claim`: either require `time.Now().Before(s.timelock)`, or change the package doc to say a claim is still possible after expiry until someone refunds.
