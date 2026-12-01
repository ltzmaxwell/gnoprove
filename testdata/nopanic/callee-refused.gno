package main

// @ nopanic
func G(s []int) int {
	return s[3]
}

// @ nopanic
func F() int {
	return G(nil)
}

func main() { println(F()) }
