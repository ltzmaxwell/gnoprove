// A crossing literal, func(cur realm), runs only through cross: an entry. It
// assumes the realm invariant and owes it on exit, so one that breaks it (lit1)
// fails there; one that keeps it (lit2) verifies.
// @ invariant count >= 0
package crosslit

import "gno.land/r/gov/dao"

var count int

func Breaks(cur realm) dao.ProposalRequest {
	cb := func(cur realm) error {
		count = -1
		return nil
	}
	return dao.NewProposalRequest("t", "d", dao.NewSimpleExecutor(0, cur, cb, ""))
}

func Keeps(cur realm) dao.ProposalRequest {
	cb := func(cur realm) error {
		if count < 1000 {
			count = count + 1
		}
		return nil
	}
	return dao.NewProposalRequest("t", "d", dao.NewSimpleExecutor(0, cur, cb, ""))
}
