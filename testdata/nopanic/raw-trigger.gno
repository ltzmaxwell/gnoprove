package main

// @ nopanic
func F() int {
	// @ raw assert (forall k: Seq[Int] :: {strLt(k, k)} strLt(k, k) == strLt(k, k))
	return 1
}

func main() { println(F()) }
