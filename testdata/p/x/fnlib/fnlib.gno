package fnlib

// No contracts on purpose: a caller cannot see what these do (T225).

type T struct {
	N int
}

// Run calls f at once.
func Run(f func()) { f() }

var kept func()

// Keep stores f; Fire calls it later.
func Keep(f func()) { kept = f }

func Fire() {
	if kept != nil {
		kept()
	}
}

// Make returns a function that writes p.N.
func Make(p *T) func() { return func() { p.N = 5 } }

// H holds a function in a field; the Take* functions may run what they get.
type H struct {
	F func()
}

func TakeH(h H) { h.F() }

func TakeSlice(fs []func()) { fs[0]() }

func TakeMap(m map[string]func()) { m["k"]() }

func TakeAny(xs ...any) {}
