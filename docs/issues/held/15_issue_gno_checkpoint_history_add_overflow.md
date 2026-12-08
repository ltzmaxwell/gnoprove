# Issue: `p/nt/checkpoint/v0/checkpoint.gno`: exported `History.Add(height, delta)` performs unchecked `int64` addition and silently wraps on overflow

**Target:** `gnolang/gno`
**Severity:** Drop
**Check:** Checked 2026-12-04 against gnolang/gno master 4c8ca191a. Not real upstream: `p/nt/checkpoint/v0` does not exist on gnolang/gno master or any PR; it is only in your local branch `my-apps` (32dc0d784). Fix it there.

---

### Summary
In `examples/gno.land/p/nt/checkpoint/v0/checkpoint.gno:129-135`, the exported method `History.Add` computes `next := h.Latest() + delta` with no overflow check — even though `votes.gno` in the same package already defines `addChecked` and `ErrOverflow` to prevent signed `int64` wraparound:

```go
func (h *History) Add(height, delta int64) (int64, error) {
	next := h.Latest() + delta
	if err := h.Push(height, next); err != nil {
		return h.Latest(), err
	}
	return next, nil
}
```

Confirmed on live GnoVM (`gno test`):
- `h.Add(1, math.MaxInt64)` followed by `h.Add(2, 1)` returns **`(-9223372036854775808, <nil>)`**, silently recording a negative checkpoint.

### Minimal Verification Showcase (`gnoprove`)

Save the following as `checkpoint_add.gno` and run `gnoprove -check-overflow -verify -vacuity checkpoint_add.gno`:

```go
package checkpoint_showcase

const (
	maxInt64 = 9223372036854775807
	minInt64 = -9223372036854775808
)

// Verbatim arithmetic of History.Add: `next := latest + delta`.
func Add(latest, delta int64) int64 {
	next := latest + delta
	return next
}
```

- **Before (unchecked `latest + delta`)** — `gnoprove -check-overflow -verify -vacuity checkpoint_add.gno`:
  ```text
  no vacuity: all 4 contracts are satisfiable
  checkpoint_add.gno:10: in Add: [0] Assert might fail. Assertion int64 bounds(latest + delta) might not hold. (integer overflow/underflow)
      generated: assert inI64((latest + delta)) // overflow
  ```
- **After (guarding with `delta > 0 && latest > maxInt64-delta` / `delta < 0 && latest < minInt64-delta`)** — `gnoprove -check-overflow -verify -vacuity checkpoint_add.gno`:
  ```text
  no vacuity: all 4 contracts are satisfiable
  verified (0 errors, non-vacuous)
  ```

### Suggested Fix
Check signed `int64` bounds before computing `next := h.Latest() + delta` in `History.Add` and return `(h.Latest(), ErrOverflow)` on overflow/underflow (matching `votes.gno`'s `addChecked`).

*(Verified with [gnoprove](https://github.com/ltzmaxwell/gnoprove).)*
