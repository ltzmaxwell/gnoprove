// A type invariant with an explicit binder, owed by methods whose receivers
// are named otherwise: a writer of the tree gets it whole, a reader a half,
// and a predicate the author already grants is not granted twice.
package typeinv

import "gno.land/p/nt/avl/v0"

// @ use "avl/ledger"

// @ invariant Ledger(led): led.total == sum(led.bals)
type Ledger struct {
	total int64
	bals  avl.Tree
}

// @ requires n >= 0 && l.total+n <= 9223372036854775807
// @ requires bal(l.bals, k) == 0
func (l *Ledger) Put(k string, n int64) {
	l.bals.Set(k, n)
	l.total = l.total + n
}

func (l *Ledger) Has(k string) bool { return l.bals.Has(k) }

// @ requires acc(Tree(x.bals))
// @ ensures  acc(Tree(x.bals))
func (x *Ledger) Own() int { return x.bals.Size() }

// Every exported entry that returns or receives a Counter owes it: the
// constructor establishes it, Reset keeps it, Find may return nil.
// @ invariant Counter(c): c.n >= 0 && c.n <= c.max
type Counter struct{ n, max int }

// @ requires max >= 0
func NewCounter(max int) *Counter { return &Counter{max: max} }

func Reset(c *Counter) { c.n = 0 }

func Find(ok bool) *Counter {
	if ok {
		return &Counter{}
	}
	return nil
}

func (c *Counter) Inc() {
	if c.n < c.max {
		c.n = c.n + 1
	}
}

// A parameter named like the binder: the clause is stated on x, and c here
// is only the int.
func (x *Counter) AtLeast(c int) bool { return x.n >= c }

// A clause may read a package variable nothing exported writes.
var floor = 0

// @ invariant Gauge(g): g.level >= floor
type Gauge struct{ level int }

func (g *Gauge) Raise() {
	if g.level < 1000 {
		g.level = g.level + 1
	}
}
