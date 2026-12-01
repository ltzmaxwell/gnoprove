package main

type E struct{}

// @ nopanic
func F(p *E) {
	*p = E{}
}

func main() { F(nil) }
