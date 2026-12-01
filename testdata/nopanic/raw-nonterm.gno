package main

/*@raw
method Lemma()
  ensures false
{
  while (true) {}
}
@*/

// @ nopanic
func F() int {
	// @ raw Lemma()
	panic("boom")
}

func main() { println(F()) }
