package main

// @ nopanic
func R6CallCmt() int {
	// @ raw strLt(k /*)
	panic("boom")
}

func main() { println(R6CallCmt()) }
