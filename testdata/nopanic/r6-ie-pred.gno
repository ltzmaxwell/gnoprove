package main

/*@raw
predicate R6P() { [false, true] }
@*/

// @ nopanic
func R6IePred() int {
	// @ raw fold R6P()
	// @ raw unfold R6P()
	panic("boom")
}

func main() { println(R6IePred()) }
