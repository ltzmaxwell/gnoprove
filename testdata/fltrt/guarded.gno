package main

// @ nopanic
// @ requires x >= -9007199254740992 && x <= 9007199254740992
func F(x int) {
	if int(float64(x)) != x {
		panic("x")
	}
}

func main() { F(1) }
