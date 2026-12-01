package main

func F(m map[string]int) { m["a"] = 1 }

func main() {
	var m map[string]int
	F(m)
}
