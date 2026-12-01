// A refused exported function still runs on chain: a call through an
// interface can re-enter it, so what it writes must be forgotten after the
// call. Bad is refused (recover), Good's "still zero" claim must fail.
package refusedentry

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
func Good(i I) {
	g = 0
	i.M()
}

