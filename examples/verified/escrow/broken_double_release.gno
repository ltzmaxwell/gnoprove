package escrow

// escrow is unexported: a zero value built outside would have no parties.
// @ invariant escrow(e): e.buyer != "" && e.seller != "" && e.arbiter != "" && e.amount >= 0 && e.released >= 0 && e.refunded >= 0 && (e.state == 0 || e.state == 1 || e.state == 2) && (e.state == 0 ==> e.released == 0 && e.refunded == 0) && (e.state == 1 ==> e.released == e.amount && e.refunded == 0) && (e.state == 2 ==> e.refunded == e.amount && e.released == 0)
type escrow struct {
	buyer    address
	seller   address
	arbiter  address
	amount   int64
	state    int
	released int64
	refunded int64
}

// @ ensures result ==> old(e.state) == 0 && (caller == e.buyer || caller == e.arbiter) && e.state == 1 && e.released == e.amount && e.refunded == 0
func (e *escrow) Release(caller address) bool {
	// BUG: omits state == 0 check, allowing double release or release after refund.
	if caller != e.buyer && caller != e.arbiter {
		return false
	}
	e.state = 1
	e.released = e.amount
	return true
}
