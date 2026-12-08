# Issue: `r/demo/counter/counter.gno`: `Increment()` performs unchecked `counter++` (signed `int64` overflow)

**Target:** `gnolang/gno`
**Severity:** Drop
**Check:** Checked 2026-12-04 against gnolang/gno master 4c8ca191a. Unreachable: wrapping needs 2^63 transactions.

---

### Summary
In `examples/gno.land/r/demo/counter/counter.gno:7-10`, `Increment` executes `counter++` with no overflow check, wrapping `math.MaxInt64` to `math.MinInt64`.

### Minimal Verification Showcase (`gnoprove`)

Save the following as `counter_overflow.gno` and run `gnoprove -check-overflow -verify -vacuity counter_overflow.gno`:

```go
package counter_showcase

const maxInt64 = 9223372036854775807

func Increment(counter int) int {
	counter++
	return counter
}
```

- **Before (unchecked `counter++`)** — `gnoprove -check-overflow -verify -vacuity counter_overflow.gno`:
  ```text
  no vacuity: all 4 contracts are satisfiable
  counter_overflow.gno:6: in Increment: [0] Assert might fail. Assertion int64 bounds(counter + 1) might not hold. (integer overflow/underflow)
      generated: assert inI64(counter_l + 1) // overflow
  ```
- **After (`if counter == maxInt64 { panic("counter overflow") }`)** — `gnoprove -check-overflow -verify -vacuity counter_overflow.gno`:
  ```text
  no vacuity: all 4 contracts are satisfiable
  verified (0 errors, non-vacuous)
  ```

### Suggested Fix
Guard `if counter == math.MaxInt { panic("counter overflow") }` before `counter++` (or use `uint64` with an explicit ceiling check).

*(Verified with [gnoprove](https://github.com/ltzmaxwell/gnoprove).)*
