package seal5

import "x/lib"

// lib.EN has an exported embedded field: not sealed, still self-referring.
// @ ensures res0 == 0
func F() int {
	e := &lib.EN{EN: &lib.EN{EN: &lib.EN{}}}
	v := e.EN.EN.V
	lib.SetEN(e)
	return e.EN.EN.V - v
}
