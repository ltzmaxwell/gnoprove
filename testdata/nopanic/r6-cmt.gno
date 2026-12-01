package main

// @ nopanic
func R6Cmt() int {
	// @ raw assert true /*
	panic("boom")
	// @ raw assert true */
}

func main() { println(R6Cmt()) }
