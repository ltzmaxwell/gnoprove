package main

// @ nopanic
func F(x float64) int {
	switch x {
	case 1:
		return 1
	}
	return 2
}

func main() { println(F(1.5)) }
