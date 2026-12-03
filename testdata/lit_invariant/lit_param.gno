// A literal's own parameter named like the receiver is not the receiver: the
// invariant names a value the literal does not hold, so it may not assume it.
package p

// @ invariant Ledger(led): led.total >= 0
type Ledger struct{ total int }

type Hook interface{ Run() }

// @ requires led.total >= 0
func (led *Ledger) Check(h Hook) func(Ledger) int {
	return func(led Ledger) int {
		h.Run()
		ok := led.total >= 0
		// @ assert ok
		return led.total
	}
}

// A second method names its receiver otherwise, so the binder is not one
// name shared by every method.
func (l *Ledger) Total() int { return l.total }
