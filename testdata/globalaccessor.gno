package globalaccessor

// A package-level variable of struct type that nothing assigns: its field
// still has to be declared before a body reads it.

var handler post

type post struct{ n int }

func Handle() int {
	return handler.n
}
