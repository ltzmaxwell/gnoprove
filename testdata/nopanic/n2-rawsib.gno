package main

// The planted axiom must parse (G's body lands on lieBody), or the smoke
// check never runs and run.sh cannot see it fire.
// @ raw requires true {}
// @ raw domain Lie {
// @ raw function lieF(i: Int): Int
// @ raw axiom lie { forall i: Int :: { lieF(i) } lieF(i) == 0 && lieF(i) == 1 }
// @ raw axiom lie2 { lieF(0) == 0 }
// @ raw }
// @ raw method lieBody()
func G() {}

// @ nopanic
func F() int { panic("boom") }

func main() { println(F()) }
