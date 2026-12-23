package a

// The invariant is about the package's count; every claim below is false.
//
// @ invariant count >= 0
var count int

func Put(n int) { count = n }

// @ ensures result >= 0
func Id(count int) int { return count }

// @ ensures result >= 0
func Named(v int) (count int) {
	count = v
	return
}
