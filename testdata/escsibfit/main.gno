// g calls sib, a sibling that runs a stored handler: C1 is re-entering, so
// run1's call through it owes the invariant, and Do breaks it across run1.
// @ invariant a == b
package escsibfit

var a, b int

var hs = map[string]func(){}

func fix() {
	if a != b {
		a = 1
		b = 2
	}
}

func Reg(k string) { hs[k] = fix }

/*@
contract C1()
@*/

// @ requires cb is C1
func run1(cb func()) { cb() }

func g() { sib() }

func Do() {
	a = a + 1
	run1(g)
	b = b + 1
}
