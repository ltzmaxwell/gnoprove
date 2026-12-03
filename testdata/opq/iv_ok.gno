package iv_ok

type W interface{ Set(any) }
type S struct{}

func (S) Set(x any) { _ = x }

// Honest twin: len is called and Set touches only m, never n.
// @ ensures res0 == 1
func F() int {
	n := 1
	m := 2
	var w W = S{}
	_ = len("ab")
	w.Set(&m)
	return n
}

func main() { println(F()) }
