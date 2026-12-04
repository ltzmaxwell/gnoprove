# Issue: `p/onbloc/int256/v0/conversion.gno`: `Int.Int64()` checks `BitLen() > 64` instead of `> 63`, silently flipping signs instead of panicking

**Target:** `gnolang/gno`
**Severity:** High

---

### Summary
In `examples/gno.land/p/onbloc/int256/v0/conversion.gno:40-53`, `Int.Int64()` guards overflow with `BitLen() > 64`:

```go
func (z *Int) Int64() int64 {
	if z.Sign() >= 0 {
		if z.value.BitLen() > 64 {
			panic("overflow: int256 does not fit in int64 type")
		}
		return int64(z.value.Uint64())
	}
	var temp uint256.Uint
	temp.Sub(uint256.NewUint(0), &z.value) // temp = -z.value
	if temp.BitLen() > 64 {
		panic("overflow: int256 does not fit in int64 type")
	}
	return -int64(temp.Uint64())
}
```

A signed `int64` holds only `[-(2^63), 2^63 - 1]`, so any value with `BitLen() == 64` (except `-2^63`) does **not** fit in `int64` yet passes the guard and silently flips sign.

Confirmed on live GnoVM (`gno test`):
- `new(int256.Int).SetUint64(math.MaxUint64).Int64()` returns **`-1`** (no panic)
- `new(int256.Int).SetUint64(uint64(math.MaxInt64) + 1).Int64()` returns **`-9223372036854775808`** (`math.MinInt64`, no panic)
- `new(int256.Int).Neg(new(int256.Int).SetUint64(math.MaxUint64)).Int64()` returns **`+1`** (no panic)

### Minimal Verification Showcase (`gnoprove`)

Save the following as `int256_int64.gno` and run `gnoprove -verify -vacuity int256_int64.gno`:

```go
package int256_showcase

// Models the non-negative path of Int.Int64():
//   if z.value.BitLen() > 64 { panic(...) }
//   return int64(z.value.Uint64())
// @ requires 0 <= val && val <= 18446744073709551615
// @ requires bitLen == 64 ==> val >= 9223372036854775808
// @ requires bitLen <= 63 ==> val <= 9223372036854775807
// @ ensures  result >= 0
func Int64(val uint64, bitLen int) int64 {
	if bitLen > 64 { // BUG: should be bitLen > 63 (or val > math.MaxInt64)
		panic("overflow: int256 does not fit in int64 type")
	}
	return int64(val)
}
```

- **Before (`if bitLen > 64`)** — `gnoprove -verify -vacuity int256_int64.gno`:
  ```text
  no vacuity: all 4 contracts are satisfiable
  int256_int64.gno:10: in Int64: [0] Postcondition of Int64 might not hold. Assertion result >= 0 might not hold.
      generated: ensures res0 >= 0
  ```
- **After (`if bitLen > 63`)** — `gnoprove -verify -vacuity int256_int64.gno`:
  ```text
  no vacuity: all 4 contracts are satisfiable
  verified (0 errors, non-vacuous)
  ```

### Suggested Fix
- Non-negative path: check `z.value.BitLen() > 63` (equivalently `z.value.GtUint64(math.MaxInt64)`).
- Negative path: check `temp.GtUint64(uint64(math.MaxInt64) + 1)` (handling `math.MinInt64` explicitly so `-math.MinInt64` does not overflow unary `-`).

*(Verified with [gnoprove](https://github.com/ltzmaxwell/gnoprove).)*
