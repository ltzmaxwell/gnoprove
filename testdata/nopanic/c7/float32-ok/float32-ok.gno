package main

// @ nopanic
func F(x float32) int {
	if x < 0 {
		return 1
	}
	return 2
}

func main() { println(F(-1.5)) }
