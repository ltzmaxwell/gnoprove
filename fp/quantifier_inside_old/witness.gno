package quantifierinsideold

/*@
pure func idt(i int) int {
	i
}
@*/

// old: k was 7 on entry
func F(k int) bool {
	was := k
	k = 7
	// @ assert old((forall i int :: {idt(i)} i == k ==> idt(i) == 7))
	return was == 7
}

// old: k was 7 at L
func G(k int) bool {
	was := k
	// @ label L
	k = 7
	// @ assert old[L]((forall i int :: {idt(i)} i == k ==> idt(i) == 7))
	return was == 7
}

// old: some i is k and is 7
func H(k int) bool {
	was := k
	k = 7
	// @ assert idt(7) == 7
	// @ assert old((exists i int :: {idt(i)} i == k && idt(i) == 7))
	return was == 7
}
