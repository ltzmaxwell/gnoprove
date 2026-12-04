// Excerpt from gno.land/p/nt/avl/pager/v0/pager.gno:74-78
// and gno.land/p/nt/bptree/pager/v0/pager.gno:77-81 (GetPageWithSize).
//
// Bug: When totalItems == 0 (totalPages == 0) and pageNumber == 1, the
// out-of-range branch sets `HasPrev = pageNumber > 0`, returning HasPrev == true
// on page 1 of an empty tree.
//
// Run:
//   gnoprove -verify -vacuity examples/annotated/04_pager_empty_hasprev.gno
package pager_showcase

// HasPrevBuggy models the verbatim out-of-range branch of GetPageWithSize.
// Fails the postcondition that an empty collection (totalPages == 0) has no previous page.
// @ requires totalPages >= 0
// @ ensures  totalPages == 0 ==> !result
func HasPrevBuggy(pageNumber, totalPages int) bool {
	if pageNumber < 1 {
		return false
	}
	if pageNumber > totalPages {
		return pageNumber > 0
	}
	return pageNumber > 1
}

// HasPrevFixed requires totalPages > 0 (and pageNumber > 1) before reporting HasPrev.
// @ requires totalPages >= 0
// @ ensures  totalPages == 0 ==> !result
func HasPrevFixed(pageNumber, totalPages int) bool {
	if pageNumber < 1 {
		return false
	}
	if pageNumber > totalPages {
		return totalPages > 0 && pageNumber > 1
	}
	return pageNumber > 1
}
