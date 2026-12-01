// A raw Viper comment ending in a brace must not count as a block opener,
// a block closed on the same line as code (`assert true }`) must still
// close, and a brace inside a string literal is not code: the method after
// them all has to be probed, else its `requires false` is dropped and the
// run reports no vacuity.
package demo

type T struct{ n int }

// @ requires acc(t.n)
func (t *T) Main() {
	// @raw // a raw Viper comment that ends with a brace {
	// @raw if ((true)) {
	// @raw assert true } // closes the if on the same line
	// @raw assert "a{b" == "a{b"
	t.n = 1
}

// @ requires false
func (t *T) Unsat() {
	t.n = 1
}
