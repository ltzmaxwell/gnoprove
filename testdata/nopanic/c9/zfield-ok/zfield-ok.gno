package main

type Z struct{ f int }
type S struct{ z *Z }

// @ nopanic
// @ requires s.z != nil && acc(s.z.f)
func F(s S) int {
	return s.z.f
}

func main() { println(F(S{&Z{1}})) }
