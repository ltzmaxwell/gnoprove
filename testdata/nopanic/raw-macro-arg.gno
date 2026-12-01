package main

/*@raw
define Skip() {
  assume false
}
@*/

// @ nopanic
func F() int {
	// @ raw assert Skip() == true
	panic("boom")
}

func main() { println(F()) }
