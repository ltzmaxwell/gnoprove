# Issue: `p/gnoswap/gnsmath/v1`: `SafeMulDivInt64(a, b, 0)` returns `0` instead of panicking when `a == 0 || b == 0`

**Target:** `gnoswap-labs/gnoswap`
**Severity:** Low

---

### Summary
In `contract/p/gnoswap/gnsmath/v1/safe_math.gno:116-122`, the doc comment states *"Panics if the 256-bit product overflows, `c` is zero, or the quotient is outside the representable int64 range"*, but the early return `if a == 0 || b == 0 { return 0 }` runs before dividing by `c`, so `SafeMulDivInt64(1, 0, 0)` or `SafeMulDivInt64(0, 5, 0)` silently returns `0` instead of panicking.

### Minimal Verification Showcase (`gnoprove`)

Save the following as `muldiv.gno` and run `gnoprove -audit muldiv.gno`:

```go
package gnsmath

// Contract from doc comment: if SafeMulDivInt64 returns normally, c must be non-zero.
//@ ensures c != 0
func SafeMulDivInt64(a, b, c int64) int64 {
	if a == 0 || b == 0 { // BUG: returns 0 even when c == 0
		return 0
	}
	if c == 0 {
		panic("division by zero")
	}
	return (a / c) * b
}
```

- **Before (`if a == 0 || b == 0` first)** — `gnoprove -audit muldiv.gno`:
  ```text
  verdict: "failed"
  Postcondition of SafeMulDivInt64 might not hold. Assertion c != 0 might not hold.
  where: a = 1, b = 0, c = 0, result = 0
  ```
- **After (moving `if c == 0 { panic("division by zero") }` above `if a == 0 || b == 0`)** — `gnoprove -audit muldiv.gno`:
  ```text
  verdict: "verified"  (1/1 function, vacuity PASS/PASS)
  ```

*(Verified with [gnoprove](https://github.com/ltzmaxwell/gnoprove).)*
