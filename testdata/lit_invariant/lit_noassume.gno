// A closure that captures the receiver gets no access to the receiver's
// fields, so it cannot assume the invariant the method holds.
package p

// @ invariant Ledger(led): led.total >= 0
type Ledger struct{ total int }

type Hook interface{ Run() }

type Box struct{ f func() }

// @ requires led.total >= 0
func (led *Ledger) Do(h Hook) *Box {
	return &Box{f: func() {
		ok := led.total >= 0
		// @ assert ok
		h.Run()
	}}
}

// A second method names its receiver otherwise, so the binder is not one
// name shared by every method.
func (l *Ledger) Total() int { return l.total }
