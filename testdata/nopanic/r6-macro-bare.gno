package main

/*@raw
define R6Skip { assume false }
@*/

// @ nopanic
func R6MacroBare() int {
	// @ raw assert true R6Skip
	panic("boom")
}

func main() { println(R6MacroBare()) }
