package main

// @ nopanic
func F(s []int) { s[0] = 1 }

func main() {
	s := []int{0}
	F(s)
}
