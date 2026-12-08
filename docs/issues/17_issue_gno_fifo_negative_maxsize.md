# Issue: `p/moul/fifo/v0`: `New(maxSize)` accepts a negative size, and the list then holds one item

**Target:** `gnolang/gno`
**Severity:** Info (caller error; the one in-tree caller passes 100)
**Checked:** 2026-12-04, live result and gnoprove output below reproduced on master `4c8ca191a`.

---

### Summary
In `examples/gno.land/p/moul/fifo/v0/fifo.gno`, `SetMaxSize` turns a negative size into `0`, but `New` does not, and `Prepend` / `Append` only stop on `l.maxSize == 0`. On master, `l := fifo.New(-5); l.Append("a"); l.Prepend("b")` gives `Size() == 1`, `MaxSize() == -5`, so `Size() <= MaxSize()` is broken.

### Showcase (`gnoprove -verify -vacuity`)
```go
// One Append on an empty list made by New(maxSize).
// @ requires maxSize <= 0
// @ ensures  result == 0
func AppendSize(maxSize int) int {
	if maxSize == 0 {
		return 0
	}
	return 1
}
```
```text
in AppendSize: [0] Postcondition of AppendSize might not hold. Assertion result == 0 might not hold.
```
With `if maxSize <= 0`: `verified 1 functions`, no vacuity.

### Suggested fix
In `New`, clamp `maxSize < 0` to `0` as `SetMaxSize` does (or test `l.maxSize <= 0` in `Prepend` and `Append`).
