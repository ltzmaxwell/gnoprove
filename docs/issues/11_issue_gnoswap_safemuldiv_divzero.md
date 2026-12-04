# Issue: `p/gnoswap/gnsmath/v1`: `SafeMulDivInt64(a, b, 0)` returns `0` instead of panicking when `a == 0 || b == 0`

**Target:** `gnoswap-labs/gnoswap`
**Severity:** Low

---

### Summary
In `contract/p/gnoswap/gnsmath/v1/safe_math.gno:116-122`:
```go
// Panics if the 256-bit product overflows, c is zero, or the quotient is outside
// the representable int64 range.
func SafeMulDivInt64(a, b, c int64) int64 {
	if a == 0 || b == 0 {
		return 0
	}
```
Because the early return on `a == 0 || b == 0` runs before dividing by `c`, calling `SafeMulDivInt64(0, 5, 0)` or `SafeMulDivInt64(1, 0, 0)` returns `0` silently instead of panicking on division by zero as documented.

### `gnoprove -audit` Showcase (Before → After)

**Before (verbatim early-return guard):**
```go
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
`gnoprove -audit` output:
```text
verdict: "failed"
Postcondition of SafeMulDivInt64 might not hold. Assertion c != 0 might not hold.
where: a = 1, b = 0, c = 0, result = 0
```

**After (check `c == 0` first):**
```go
//@ ensures c != 0
func SafeMulDivInt64(a, b, c int64) int64 {
	if c == 0 {
		panic("division by zero")
	}
	if a == 0 || b == 0 {
		return 0
	}
	return (a / c) * b
}
```
`gnoprove -audit` output: **`verdict: "verified"`** (`1/1` function, `vacuity PASS/PASS`).
