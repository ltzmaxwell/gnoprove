# Issue: `avl/pager/v0` and `bptree/pager/v0`: page 1 of an empty tree reports `HasPrev == true`

**Target:** `gnolang/gno`
**Severity:** Info (wrong UI flag)
**Checked:** 2026-12-04, live result and gnoprove output below reproduced on master `4c8ca191a`.

---

### Summary
`examples/gno.land/p/nt/avl/pager/v0/pager.gno:74-78` and `p/nt/bptree/pager/v0/pager.gno:77-81`:
```go
if pageNumber > totalPages {
	page.PageNumber = pageNumber
	page.HasPrev = pageNumber > 0
	return page
}
```
On an empty tree `totalPages == 0`, so page 1 takes this branch. On master, `GetPageWithSize(1, 10)` on an empty `avl.Tree` gives `HasPrev true TotalPages 0`, so a UI shows a "previous" link to nothing.

### Showcase (`gnoprove -verify -vacuity`)
```go
// @ requires totalPages >= 0
// @ ensures  totalPages == 0 ==> !result
func HasPrev(pageNumber, totalPages int) bool {
	if pageNumber < 1 {
		return false
	}
	if pageNumber > totalPages {
		return pageNumber > 0
	}
	return pageNumber > 1
}
```
```text
in HasPrev: [0] Postcondition of HasPrev might not hold. Assertion totalPages == 0 ==> !result might not hold.
```
With `return totalPages > 0 && pageNumber > 1`: `verified 1 functions`, no vacuity.

### Suggested fix
In both pagers, set `page.HasPrev = totalPages > 0` in the `pageNumber > totalPages` branch.
