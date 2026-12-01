package rangere

// @ nopanic
func F() int {
	s := []int{1, 2, 3}
	n := 0
	for _, v := range s {
		s = []int{}
		n += v
	}
	if n != 1 {
		panic("range evaluated once")
	}
	return n
}

func main() {
	println(F())
}
