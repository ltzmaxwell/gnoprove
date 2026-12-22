package escrow

const (
	StateOpen     = 0
	StateReleased = 1
	StateRefunded = 2
)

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

// @ requires buyer != "" && seller != "" && arbiter != "" && amount >= 0
// @ ensures  result != nil && result.state == 0 && result.amount == amount
func NewEscrow(buyer, seller, arbiter address, amount int64) *escrow {
	return &escrow{
		buyer:   buyer,
		seller:  seller,
		arbiter: arbiter,
		amount:  amount,
		state:   StateOpen,
	}
}

// @ ensures result ==> old(e.state) == 0 && (caller == e.buyer || caller == e.arbiter) && e.state == 1 && e.released == e.amount && e.refunded == 0
// @ ensures !result ==> e.state == old(e.state) && e.released == old(e.released) && e.refunded == old(e.refunded)
func (e *escrow) Release(caller address) bool {
	if e.state != StateOpen {
		return false
	}
	if caller != e.buyer && caller != e.arbiter {
		return false
	}
	e.state = StateReleased
	e.released = e.amount
	return true
}

// @ ensures result ==> old(e.state) == 0 && (caller == e.seller || caller == e.arbiter) && e.state == 2 && e.refunded == e.amount && e.released == 0
// @ ensures !result ==> e.state == old(e.state) && e.released == old(e.released) && e.refunded == old(e.refunded)
func (e *escrow) Refund(caller address) bool {
	if e.state != StateOpen {
		return false
	}
	if caller != e.seller && caller != e.arbiter {
		return false
	}
	e.state = StateRefunded
	e.refunded = e.amount
	return true
}
