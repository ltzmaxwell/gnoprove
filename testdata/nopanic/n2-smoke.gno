package main

/*@raw
domain Lie {
	function lieF(i: Int): Int
	axiom lie { forall i: Int :: { lieF(i) } lieF(i) == 0 && lieF(i) == 1 }
	axiom lie2 { lieF(0) == 0 }
}
@*/

func G() {}

// @ nopanic
func F() int { panic("boom") }

func main() { println(F()) }
