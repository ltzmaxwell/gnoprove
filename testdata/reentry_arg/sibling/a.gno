package p

// @ invariant Ledger(led): led.total >= 0
type Ledger struct{ total int }

// @ ensures res0 >= 0
func (l *Ledger) Run(cb func()) int { cb(); return l.total }
