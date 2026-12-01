package main

/*@raw
method R6GotoLemma()
  ensures false
  decreases
{
  label top
  goto top
}
@*/

// @ nopanic
func R6LemmaGoto() int {
	// @ raw R6GotoLemma()
	panic("boom")
}

func main() { println(R6LemmaGoto()) }
