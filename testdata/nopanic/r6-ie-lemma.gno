package main

/*@raw
method R6Lemma()
  ensures [false, true]
  decreases
{
}
@*/

// @ nopanic
func R6IeLemma() int {
	// @ raw R6Lemma()
	panic("boom")
}

func main() { println(R6IeLemma()) }
