package feetoken

// @ invariant Ledger(l): l.sender >= 0 && l.recipient >= 0 && l.treasury >= 0 && l.totalSupply >= 0 && l.sender + l.recipient + l.treasury == l.totalSupply
type Ledger struct {
	sender      int64
	recipient   int64
	treasury    int64
	totalSupply int64
}

// @ requires amount > 0 && fee > 0 && fee <= amount
func (l *Ledger) TransferWithFee(amount, fee int64) bool {
	if amount > l.sender {
		return false
	}
	// BUG: credits full amount to recipient AND fee to treasury, inflating supply!
	l.sender -= amount
	l.recipient += amount
	l.treasury += fee
	return true
}
