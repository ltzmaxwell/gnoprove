package main

// @ nopanic
func F(p *int) { *p++ }

func main() {
	n := 0
	F(&n)
	println(n)
}
