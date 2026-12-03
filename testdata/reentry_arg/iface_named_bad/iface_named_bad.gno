package p

// @ invariant Ledger(led): led.total >= 0
type Ledger struct{ total int }

type Totaler interface{ Total() int }
type Hook interface{ Use(t Totaler) }

func Do(h Hook) {
	x := &Ledger{total: 5}
	x.total = -1
	h.Use(x)
}

func (l *Ledger) Total() int { return l.total }
