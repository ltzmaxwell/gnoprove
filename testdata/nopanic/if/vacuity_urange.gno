package main

// @ nopanic if u < 0
func F(u uint8) uint8 {
	return 100 / u
}

func main() { println(F(1)) }
