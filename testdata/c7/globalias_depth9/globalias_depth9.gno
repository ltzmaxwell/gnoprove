package globalias_depth9

type A struct{ n int }

var ga = &A{}
var gc = &A{}

/*@
predicate P1(a *A) { owns(P2(a)) }
predicate P2(a *A) { owns(P3(a)) }
predicate P3(a *A) { owns(P4(a)) }
predicate P4(a *A) { owns(P5(a)) }
predicate P5(a *A) { owns(P6(a)) }
predicate P6(a *A) { owns(P7(a)) }
predicate P7(a *A) { owns(P8(a)) }
predicate P8(a *A) { owns(P9(a)) }
predicate P9(a *A) { owns(P10(a)) }
predicate P10(a *A) { owns(a.n) }
@*/

// @ requires owns(P1(ga)) && owns(gc.n)
// @ ensures res0 == 0
func Get() int {
	return 0
}
