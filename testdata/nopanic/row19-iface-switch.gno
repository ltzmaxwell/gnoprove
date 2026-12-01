package main

// @ nopanic
func F(x any) int {
	switch x {
	case 1:
		return 0
	}
	return 1
}

func main() { println(F(1)) }
