// breaks is declared here and taken as a method value in use.gno: it
// escapes, so even translated alone this file proves it as an entry, and
// breaking the invariant must FAIL at its exit.
// @ invariant n >= 0
package escsib

var n int

type T struct{ k int }

func (t *T) breaks() { n = -1 }

func Get() int { return n }
