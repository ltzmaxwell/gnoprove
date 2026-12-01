package main

// @ nopanic
func F(s []int) int {
	t := 0
	// @ decreases _
	for range s {
		t++
	}
	return t
}

func main() { println(F(nil)) }
