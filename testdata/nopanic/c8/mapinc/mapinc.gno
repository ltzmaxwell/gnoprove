package main

// @ nopanic
func F(m map[string]int) {
	m["a"]++
}

func main() { F(nil) }
