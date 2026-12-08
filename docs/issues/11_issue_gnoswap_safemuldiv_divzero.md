# Issue: `gnsmath/v1`: `SafeMulDivInt64(a, b, 0)` returns `0` instead of panicking when `a == 0 || b == 0`

**Target:** `gnoswap-labs/gnoswap`
**Severity:** Info (doc/code mismatch; all 7 callers pass a constant divisor of 100 or 10000)
**Checked:** 2026-12-04 against the default branch; gnoprove output below reproduced.

---

### Summary
`contract/p/gnoswap/gnsmath/v1/safe_math.gno:116-122`: the doc comment says the function "panics if ... `c` is zero", but `if a == 0 || b == 0 { return 0 }` runs before the `c` check, so `SafeMulDivInt64(0, 5, 0)` returns `0`.

### Showcase (`gnoprove -verify -vacuity`)
```go
package gnsmath

// If SafeMulDivInt64 returns, c was non-zero (from the doc comment).
//@ ensures c != 0
func SafeMulDivInt64(a, b, c int64) int64 {
	if a == 0 || b == 0 {
		return 0
	}
	if c == 0 {
		panic("division by zero")
	}
	return (a / c) * b
}
```
```text
in SafeMulDivInt64: [0] Postcondition of SafeMulDivInt64 might not hold. Assertion c != 0 might not hold.
```
With the `c == 0` check moved first: `verified 1 functions`, no vacuity.

### Suggested fix
Check `c == 0` before the `a == 0 || b == 0` early return (same in any sibling `MulDiv` helpers with that shape).
