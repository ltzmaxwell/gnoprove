# Issue: `p/nt/avl/pager/v0` & `p/nt/bptree/pager/v0`: `GetPageWithSize(1, pageSize)` returns `HasPrev == true` on an empty tree

**Target:** `gnolang/gno`
**Severity:** Low

---

### Summary
In both `examples/gno.land/p/nt/avl/pager/v0/pager.gno:74-78` and `examples/gno.land/p/nt/bptree/pager/v0/pager.gno:77-81`, the out-of-range branch sets `page.HasPrev = pageNumber > 0`:

```go
if pageNumber > totalPages {
	page.PageNumber = pageNumber
	page.HasPrev = pageNumber > 0
	return page
}
```

When the tree is empty (`totalItems == 0`, `totalPages == 0`), calling `GetPageWithSize(1, 10)` enters `pageNumber > totalPages` (`1 > 0`) and returns `HasPrev == true` even though there are 0 items and 0 pages.

Confirmed on live GnoVM (`gno test`):
- `avl/pager` on an empty tree: `GetPageWithSize(1, 10)` returns `HasPrev = true` with `TotalPages = 0`.

### Minimal Verification Showcase (`gnoprove`)

Save the following as `pager_hasprev.gno` and run `gnoprove -verify -vacuity pager_hasprev.gno`:

```go
package pager_showcase

// @ requires totalPages >= 0
// @ ensures  totalPages == 0 ==> !result
func HasPrev(pageNumber, totalPages int) bool {
	if pageNumber < 1 {
		return false
	}
	if pageNumber > totalPages {
		return pageNumber > 0 // BUG: true when totalPages == 0 and pageNumber == 1
	}
	return pageNumber > 1
}
```

- **Before (`return pageNumber > 0`)** — `gnoprove -verify -vacuity pager_hasprev.gno`:
  ```text
  no vacuity: all 4 contracts are satisfiable
  pager_hasprev.gno:5: in HasPrev: [0] Postcondition of HasPrev might not hold. Assertion totalPages == 0 ==> !result might not hold.
      generated: ensures (totalPages == 0 ==> !(res0))
  ```
- **After (`return totalPages > 0 && pageNumber > 1`)** — `gnoprove -verify -vacuity pager_hasprev.gno`:
  ```text
  no vacuity: all 4 contracts are satisfiable
  verified (0 errors, non-vacuous)
  ```

### Suggested Fix
Set `page.HasPrev = totalPages > 0 && pageNumber > 1` (or `totalPages > 0`) in the `pageNumber > totalPages` branch of both `p/nt/avl/pager/v0/pager.gno` and `p/nt/bptree/pager/v0/pager.gno`.

*(Verified with [gnoprove](https://github.com/ltzmaxwell/gnoprove).)*
