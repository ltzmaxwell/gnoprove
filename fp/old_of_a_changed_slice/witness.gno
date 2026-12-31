package oldofachangedslice

// Grown says whether xs is as long as it was at the start.
//
// @ requires ownsAll(xs) && ownsAll(ys)
func Grown(xs, ys []int) bool {
	was := len(xs)
	xs = ys
	// @ assert len(xs) == old(len(xs))
	return len(xs) == was
}

// @ requires m != nil && w != nil && owns(m) && owns(w)
func Keys(m, w map[string]int) bool {
	_, was := m["a"]
	m = w
	// @ assert has(m, "a") == old(has(m, "a"))
	_, now := m["a"]
	return now == was
}
