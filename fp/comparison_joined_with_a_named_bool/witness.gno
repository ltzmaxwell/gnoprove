package comparisonjoinedwithanamedbool

type B bool

// F joins a comparison and a named bool: in Go the whole has the named type.
// @ requires n > 3 && f
// @ ensures result == 1
func F(n int, f B) int {
	if _, ok := any(n > 3 && f).(B); ok {
		return 1
	}
	return 0
}
