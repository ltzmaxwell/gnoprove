package main

// @ nopanic
func F(x int) {
	if x == 200 {
		y := int8(float64(x))
		if int(y) != x {
			panic("wrapped")
		}
	}
}

func main() { F(200) }
