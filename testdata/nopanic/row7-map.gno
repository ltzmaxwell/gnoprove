package main

// @ nopanic
func F(m map[string]int) { m["a"] = 1 }

func main() {
	m := map[string]int{}
	F(m)
}
