package main

/*@raw
method Bad()
  decreases *
{
  while (true) {}
}
@*/

// @ nopanic
func F() int {
	// @ raw assert Bad() == 0
	panic("boom")
}

func main() { println(F()) }
