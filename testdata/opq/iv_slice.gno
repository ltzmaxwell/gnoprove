package iv_slice

type W interface{ Set(any) }
type S struct{}

func (S) Set(x any) { (*x.(*[]int))[0] = 7 }

// A built-in call must not hide that Set reaches s[0].
// @ ensures res0 == 1
func F() int {
	s := []int{1}
	var w W = S{}
	_ = len("ab")
	w.Set(&s)
	return s[0]
}

func main() { println(F()) }
