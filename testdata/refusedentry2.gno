// refusedentry with no translated entry holding g: reset is unexported and
// only Bad (refused) reaches g from outside, so what reset must forget after
// i.M() comes from Bad's Gno source. reset's "still zero" claim must fail.
package refusedentry2

type I interface{ M() }

var g int

func Bad() {
	defer func() {
		if r := recover(); r != nil {
			g = 1
		}
	}()
	g = 7
}

// @ ensures g == 0
func reset(i I) {
	g = 0
	i.M()
}
