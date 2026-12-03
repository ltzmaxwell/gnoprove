package p

// @ invariant Ledger(led): led.total >= 0
type Ledger struct{ total int }

func (l *Ledger) Total() int { return l.total }

type Hook interface{ Use(v any) }

func Do(h Hook) {
	x := &Ledger{total: 5}
	x.total = -1
	h.Use(*x)
}
