# Issue: `r/demo/defi/atomicswap/swap.gno`: `Swap.Status()` can never return `"expired"` (dead branch) and `Claim` ignores deadline

**Target:** `gnolang/gno` (distinct from `#449`)
**Severity:** Low

---

### Summary
In `examples/gno.land/r/demo/defi/atomicswap/swap.gno:74-93`, `TimeRemaining()` clamps negative durations to `0`, making `case s.TimeRemaining() < 0:` in `Status()` unreachable — an expired swap reports `"active"` forever (confirmed on live GnoVM: after expiry, `TimeRemaining() == 0s` and `Status() == "active"`).

Additionally, `Claim` (`swap.gno:48-60`) never checks `time.Now().Before(s.timelock)`, contradicting the package doc (`atomicswap.gno:10`: *"Bob can claim the assets by providing the correct secret before the timelock expires"*).

### Minimal Verification Showcase (`gnoprove`)

Save the following as `status.gno` and run `gnoprove -audit status.gno`:

```go
package atomicswap

type Swap struct {
	claimed  bool
	refunded bool
	until    int64 // time.Until(s.timelock)
}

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
	case s.TimeRemaining() < 0: // BUG: TimeRemaining() is clamped to >= 0
		return "expired"
	default:
		return "active"
	}
}
```

- **Before (`case s.TimeRemaining() < 0:`)** — `gnoprove -audit status.gno`:
  ```text
  verdict: "failed"
  Postcondition of Swap_Status might not hold. Assertion res0 == "expired" might not hold.
  ```
- **After (`case s.TimeRemaining() == 0:` or `case time.Now().After(s.timelock):`)** — `gnoprove -audit status.gno`:
  ```text
  verdict: "verified"  (2/2 functions, vacuity PASS/PASS)
  ```

*(Verified with [gnoprove](https://github.com/ltzmaxwell/gnoprove).)*
