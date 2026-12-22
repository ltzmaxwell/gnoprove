package main

// The parameter takes the name print, so the call may write through p.
//
// @ requires acc(*p)
// @ ensures result == 1
func bug(p *int, print func(*int)) int {
	*p = 1
	print(p)
	return *p
}

func run() int {
	n := 0
	return bug(&n, func(q *int) { *q = 7 })
}
