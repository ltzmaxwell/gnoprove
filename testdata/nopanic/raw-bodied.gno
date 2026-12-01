package main

/*@raw
method lem(x: Int)
  decreases
{
  assert x == x
}
@*/

// @ nopanic
func F() {
	x := 0
	_ = x
	// @ raw lem(1)
}

func main() { F() }
