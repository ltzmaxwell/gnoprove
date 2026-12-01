package main

type I interface{ Get() int }

// @ nopanic
func I_Get(i I) int { return 1 }

// @ nopanic
func F(i I) int {
	return i.Get()
}

func main() { println(F(nil)) }
