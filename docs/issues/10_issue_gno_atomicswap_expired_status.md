# Issue: `r/demo/defi/atomicswap/swap.gno`: `Swap.Status()` can never return `"expired"` (dead branch) and `Claim` ignores deadline

**Target:** `gnolang/gno` (distinct from `#449`)
**Severity:** Low

---

### Summary
In `examples/gno.land/r/demo/defi/atomicswap/swap.gno:74-93`:
```go
func (s Swap) Status() string {
	switch {
	case s.refunded:
		return "refunded"
	case s.claimed:
		return "claimed"
	case s.TimeRemaining() < 0: // unreachable!
		return "expired"
	default:
		return "active"
	}
}

func (s Swap) TimeRemaining() time.Duration {
	remaining := time.Until(s.timelock)
	if remaining < 0 {
		return 0 // clamps negative durations to 0
	}
	return remaining
}
```
Because `TimeRemaining()` clamps negative durations to `0`, `s.TimeRemaining() < 0` is mathematically unreachable — an expired swap reports `"active"` forever.

Additionally, `Claim` (`swap.gno:48-60`) does not check `time.Now().Before(s.timelock)` even though the package doc (`atomicswap.gno:10`) states *"Bob can claim the assets by providing the correct secret before the timelock expires."*

### Live GnoVM Repro
```text
after timelock expiry: TimeRemaining=0s, Status()="active" (expected "expired")
```

### `gnoprove -audit` Showcase (Before → After)

**Before (verbatim `Status`/`TimeRemaining` logic):**
```go
//@ ensures (s.until < 0 ==> result == 0) && (s.until >= 0 ==> result == s.until)
func (s Swap) TimeRemaining() int64 {
	remaining := s.until
	if remaining < 0 {
		return 0
	}
	return remaining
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
`gnoprove -audit` output:
```text
verdict: "failed"
Postcondition of Swap_Status might not hold. Assertion res0 == "expired" might not hold.
```

**After (change `case s.TimeRemaining() < 0:` to `case s.TimeRemaining() == 0:` or `case time.Now().After(s.timelock):`):**
`gnoprove -audit` output: **`verdict: "verified"`** (`2/2` functions, `vacuity PASS/PASS`).
