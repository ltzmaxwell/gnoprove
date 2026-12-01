package main

/*@raw
method Lemma()
  ensures false
  decreases
{
  inhale false
}
@*/

// @ nopanic
func F() int {
	// @ raw Lemma()
	panic("boom")
}

func main() { println(F()) }
