package feetoken

// @ invariant Ledger(l): l.sender >= 0 && l.recipient >= 0 && l.treasury >= 0 && l.totalSupply >= 0 && l.sender + l.recipient + l.treasury == l.totalSupply
type Ledger struct {
	sender      int64
	recipient   int64
	treasury    int64
	totalSupply int64
}

// @ requires initial >= 0
// @ ensures  result != nil && result.sender == initial && result.totalSupply == initial
func NewLedger(initial int64) *Ledger {
	return &Ledger{
		sender:      initial,
		totalSupply: initial,
	}
}

// @ requires amount > 0 && fee >= 0 && fee <= amount
// @ ensures  result ==> old(l.sender) >= amount && l.sender == old(l.sender) - amount && l.recipient == old(l.recipient) + (amount - fee) && l.treasury == old(l.treasury) + fee
// @ ensures  !result ==> l.sender == old(l.sender) && l.recipient == old(l.recipient) && l.treasury == old(l.treasury)
func (l *Ledger) TransferWithFee(amount, fee int64) bool {
	if amount > l.sender {
		return false
	}
	net := amount - fee
	l.sender -= amount
	l.recipient += net
	l.treasury += fee
	return true
}
