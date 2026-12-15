package a

type N int

var cnt int

func (n N) Error() string {
	cnt++
	return "c"
}

// @ ensures cnt == old(cnt)
func F(n N) (s string) {
	var e error = n
	s = e.Error()
	return
}
