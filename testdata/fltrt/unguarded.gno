package main

// @ nopanic
func F(x int) {
	if int(float64(x)) != x {
		panic("x")
	}
}

func main() { F(1) }
