# Issue: `p/onbloc/int256/v0`: `Int.Int64()` returns a wrong-sign value instead of panicking for values in [2^63, 2^64)

**Target:** `gnolang/gno`
**Severity:** Medium (silent wrong result in a math library; no in-tree caller today)
**Checked:** 2026-12-04, live results and gnoprove output below reproduced on master `4c8ca191a`.

---

### Summary
`examples/gno.land/p/onbloc/int256/v0/conversion.gno:40-53` guards `Int64()` with `BitLen() > 64`. An `int64` holds only `[-2^63, 2^63-1]`, so values whose magnitude needs exactly 64 bits pass the guard and come back with the wrong sign:

```go
func (z *Int) Int64() int64 {
	if z.Sign() >= 0 {
		if z.value.BitLen() > 64 { // lets 2^63 .. 2^64-1 through
			panic("overflow: int256 does not fit in int64 type")
		}
		return int64(z.value.Uint64())
	}
	var temp uint256.Uint
	temp.Sub(uint256.NewUint(0), &z.value)
	if temp.BitLen() > 64 { // lets -(2^64-1) .. -(2^63+1) through
		panic("overflow: int256 does not fit in int64 type")
	}
	return -int64(temp.Uint64())
}
```

On master (`gno test`), none of these panic:

| input | `Int64()` |
|---|---|
| `2^64 - 1` | `-1` |
| `2^63` | `-9223372036854775808` |
| `-(2^64 - 1)` | `1` |

`TestInt64_Panic` only covers `2^64` and `2^64 + 1`, so the gap is untested.

### Showcase (`gnoprove -verify -vacuity`)
The non-negative path, with the guard as a parameter:
```go
// @ requires 0 <= val && val <= 18446744073709551615
// @ requires bitLen == 64 ==> val >= 9223372036854775808
// @ requires bitLen <= 63 ==> val <= 9223372036854775807
// @ ensures  result >= 0
func Int64(val uint64, bitLen int) int64 {
	if bitLen > 64 {
		panic("overflow: int256 does not fit in int64 type")
	}
	return int64(val)
}
```
```text
in Int64: [0] Postcondition of Int64 might not hold. Assertion result >= 0 might not hold.
```
With `bitLen > 63`: `verified 1 functions`, no vacuity.

### Suggested fix
- Non-negative path: panic when `z.value.BitLen() > 63`.
- Negative path: panic when the magnitude is above `2^63`, and return `math.MinInt64` directly for exactly `2^63`.
- Add `9223372036854775808`, `18446744073709551615` and `-9223372036854775809` to `TestInt64_Panic`.
