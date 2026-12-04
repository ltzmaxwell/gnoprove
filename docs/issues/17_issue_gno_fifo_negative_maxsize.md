# Issue: `p/moul/fifo/v0/fifo.gno`: `New(maxSize)` does not clamp negative `maxSize`, allowing `Append`/`Prepend` to exceed `maxSize`

**Target:** `gnolang/gno`
**Severity:** Low

---

### Summary
In `examples/gno.land/p/moul/fifo/v0/fifo.gno`, `SetMaxSize` explicitly clamps negative sizes to `0` (`if maxSize < 0 { maxSize = 0 }`), but `New(maxSize)` does not clamp and both `Prepend` (line 58) and `Append` (line 102) only check `if l.maxSize == 0 { return }`.

Passing a negative `maxSize` to `fifo.New` therefore acts as a 1-element list instead of a 0-capacity list, violating `Size() <= MaxSize()`.

Confirmed on live GnoVM (`gno test`):
- `l := fifo.New(-5); l.Append("a"); l.Prepend("b")` yields `l.Size() == 1, l.MaxSize() == -5`.

### Minimal Verification Showcase (`gnoprove`)

Save the following as `fifo_maxsize.gno` and run `gnoprove -verify -vacuity fifo_maxsize.gno`:

```go
package fifo_showcase

// Models New(maxSize) followed by one Append on an empty list.
// @ requires maxSize <= 0
// @ ensures  result == 0
func AppendSize(maxSize int) int {
	if maxSize == 0 { // BUG: negative maxSize bypasses the guard
		return 0
	}
	return 1
}
```

- **Before (`if maxSize == 0`)** — `gnoprove -verify -vacuity fifo_maxsize.gno`:
  ```text
  no vacuity: all 4 contracts are satisfiable
  fifo_maxsize.gno:6: in AppendSize: [0] Postcondition of AppendSize might not hold. Assertion result == 0 might not hold.
      generated: ensures res0 == 0
  ```
- **After (`if maxSize <= 0`)** — `gnoprove -verify -vacuity fifo_maxsize.gno`:
  ```text
  no vacuity: all 4 contracts are satisfiable
  verified (0 errors, non-vacuous)
  ```

### Suggested Fix
Clamp `if maxSize < 0 { maxSize = 0 }` in `New(maxSize int)` (matching `SetMaxSize`), and guard `if l.maxSize <= 0 { return }` in `Prepend` and `Append`.

*(Verified with [gnoprove](https://github.com/ltzmaxwell/gnoprove).)*
