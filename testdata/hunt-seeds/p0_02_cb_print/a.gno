package a

type N int

var cnt int

func (n N) String() string {
	cnt++
	return "c"
}

// @ ensures cnt == old(cnt)
func F(n N) {
	println(n)
}
