package iv_false

type W interface{ Set(any) }
type S struct{}

func (S) Set(x any) { *x.(*int) = 7 }

// A built-in call must not hide that Set reaches n.
// @ ensures res0 == 1
func F() int {
	n := 1
	var w W = S{}
	_ = len("ab")
	w.Set(&n)
	return n
}

func main() { println(F()) }
