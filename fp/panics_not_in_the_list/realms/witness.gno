// PKGPATH: gno.land/r/x/pnil172
package pnil172

// @ invariant total == 0
var total int

// @ ensures result == 0
func Total() int { return total }

var (
	stop = true
	neg  = -1
	m    map[int]int
)

type T struct{ n int }

type P struct{ a any }

type I interface{ set() }

func (t *T) set() {
	total = 5
	if stop {
		panic("x")
	}
	total = 0
}

var hook I = &T{}

func Method() { hook.set() }

func Left() {
	total = 5
	y := 1
	y <<= neg
	total = 0
}

func Right() {
	total = 5
	y := 1
	y >>= neg
	total = 0
}

func Same() {
	var x, y any = []int{1}, []int{1}
	total = 5
	b := x == y
	_ = b
	total = 0
}

func SameInside() {
	x, y := P{[]int{1}}, P{[]int{1}}
	total = 5
	b := x != y
	_ = b
	total = 0
}

func Switch() {
	var x any = []int{1}
	total = 5
	switch x {
	case x:
	}
	total = 0
}

func Count() {
	total = 5
	m[1]++
	total = 0
}

// @ ensures total == 0
func fix() {
	if stop {
		panic("x")
	}
	total = 0
}

func Defer() {
	defer fix()
	total = 5
}

func Goto() {
	if stop {
		goto write
	}
check:
	if stop {
		panic("x")
	}
	total = 0
	return
write:
	total = 5
	goto check
}

func Range() {
	for total = range []int{1, 2, 3, 4, 5, 6} {
	}
	if stop {
		panic("x")
	}
	total = 0
}

type R interface{ Run() }

func Do(cur realm, r R) { r.Run() }
