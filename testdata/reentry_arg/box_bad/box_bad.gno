package p

// @ invariant Ledger(led): led.total >= 0
type Ledger struct{ total int }

func (l *Ledger) Total() int { return l.total }

type Box struct{ L Ledger }
type Hook interface{ Use(b *Box) }

func Do(h Hook) {
	b := &Box{}
	b.L.total = -1
	h.Use(b)
}
