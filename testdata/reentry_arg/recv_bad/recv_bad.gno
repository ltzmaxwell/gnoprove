package p

// @ invariant Ledger(led): led.total >= 0
type Ledger struct{ total int }

func (l *Ledger) Total() int { return l.total }

type Totaler interface{ Total() int }

func Do() int {
	x := &Ledger{total: 5}
	x.total = -1
	var t Totaler = x
	return t.Total()
}
