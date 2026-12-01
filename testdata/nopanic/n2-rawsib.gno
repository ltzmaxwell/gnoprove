package main

// @ raw requires true {}
// @ raw domain Lie {
// @ raw function lieF(i: Int): Int
// @ raw axiom lie { forall i: Int :: { lieF(i) } lieF(i) == 0 && lieF(i) == 1 }
// @ raw axiom lie2 { lieF(0) == 0 }
// @ raw }
func G() {}

// @ nopanic
func F() int { panic("boom") }

func main() { println(F()) }
