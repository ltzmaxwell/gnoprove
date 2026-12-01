package main

// @ nopanic
// @ requires n != 0
func F(n int) {
	if n == 0 {
		panic("boom")
	}
}

func main() { F(1) }
