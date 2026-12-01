package main

/*@raw
method R6Ax()
  ensures false
@*/

// @ nopanic
func R6SpaceCall() int {
	// @ raw assert true R6Ax ()
	panic("boom")
}

func main() { println(R6SpaceCall()) }
