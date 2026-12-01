package main

type E struct{}

// @ nopanic
// @ requires p != nil
func F(p *E) {
	*p = E{}
}

func main() { F(&E{}) }
