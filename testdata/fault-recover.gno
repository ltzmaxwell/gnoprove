// recover() is refused by name: a panic is `assume false`, so the path a
// recovered panic returns through is cut, and a contract would be proved
// about a program that never returns that way. Both functions are refused.
package x

type Late struct{ n int }

// Was bad.gno's recoverIsNotNil: the recovering branch must not be lost.
// @ requires acc(l.n)
// @ ensures  acc(l.n) && l.n == 4
func recoverIsNotNil(l *Late) {
	defer func() {
		if r := recover(); r != nil {
			l.n = 0
		}
	}()
	l.n = 4
}

// Was defer.gno's recovers.
// @ requires acc(l.n)
// @ ensures  acc(l.n)
// @ ensures  l.n >= 0
func recovers(l *Late) {
	defer func() {
		if r := recover(); r != nil {
			l.n = 0
		}
	}()
	l.n = 4
}
