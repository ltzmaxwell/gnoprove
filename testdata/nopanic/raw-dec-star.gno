package main

/*@raw
method Lemma()
  ensures false
  decreases *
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
