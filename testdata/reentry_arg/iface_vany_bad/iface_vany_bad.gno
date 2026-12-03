package p

// @ invariant Ledger(led): led.total >= 0
type Ledger struct{ total int }

type Hook interface{ Use(vs ...any) }

func Do(h Hook) {
	x := &Ledger{total: 5}
	x.total = -1
	h.Use(1, x)
}

func (l *Ledger) Total() int { return l.total }
