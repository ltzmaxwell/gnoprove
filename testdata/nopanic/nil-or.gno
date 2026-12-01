package main

type T struct{ X int }

// @ nopanic
// @ requires p != nil ==> acc(p.X)
func F(ok bool, p *T) int {
	if ok || p.X == 0 {
		return 1
	}
	return 0
}

func main() { println(F(false, &T{})) }
