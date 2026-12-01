package main

// @ nopanic
func F() int {
	s := []int{1, 2, 3}
	t := 0
	for _, v := range s {
		t = t + v
	}
	return t
}

func main() { println(F()) }
