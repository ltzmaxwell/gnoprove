package main

// @ nopanic
func F() int {
	s := []int{1, 2, 3}
	n := 0
	for _, v := range s {
		n += v
	}
	return n
}

func main() { println(F()) }
