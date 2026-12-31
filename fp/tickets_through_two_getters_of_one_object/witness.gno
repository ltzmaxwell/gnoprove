package ticketsthroughtwogettersofoneobject

// @ invariant total >= 0
var total int

type T struct{ n int }

var p1 = &T{}
var p2 = p1

// @ pure
func one() *T { return p1 }

// @ pure
func two() *T { return p2 }

// @ requires owns(one().n) && owns(two().n)
func F() {
	p1.n = 1
	p2.n = 2
	if p1.n == 2 {
		total = -5
	}
}

// @ ensures result >= 0
func Total() int { return total }
