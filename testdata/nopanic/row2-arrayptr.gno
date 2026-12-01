package main

// @ nopanic
func F(s []int) int {
	p := (*[2]int)(s)
	_ = p
	return 0
}

func main() { println(F(nil)) }
