package main

type Z struct{}

// @ nopanic
func (Z) M() int { return 1 }

// @ nopanic
// @ requires z != nil
func F(z *Z) int {
	return z.M()
}

func main() { println(F(&Z{})) }
