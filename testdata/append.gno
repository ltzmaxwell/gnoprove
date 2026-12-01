package demo

// Gno's append either writes into the slice's spare capacity or moves the
// elements to fresh storage. Which one it did is observable only through
// another slice over the same backing array, so the model consumes the
// whole array up to the capacity: then no such slice can exist and the two
// cases cannot be told apart. The price is that the slice appended to is
// gone afterwards -- reading it is refused, see bad.gno.

// A nil slice has length and capacity zero, and appending to one is the
// commonest shape in Gno.
// @ ensures acc(res)
// @ ensures len(res) == 2
// @ ensures acc(res[0]) && acc(res[1])
// @ ensures res[0] == 1 && res[1] == 2
func two() (res []int) {
	var out []int
	out = append(out, 1)
	out = append(out, 2)
	return out
}

// Several at once: append(s, a, b) is append(append(s, a), b).
// @ ensures acc(res)
// @ ensures len(res) == 3
// @ ensures acc(res[2]) && res[2] == 30
func three() (res []int) {
	var out []int
	out = append(out, 10, 20, 30)
	return out
}

// make's third argument is the room append may write into without moving.
// @ requires n >= 0
// @ ensures  acc(res)
// @ ensures  len(res) == 1
func reserved(n int) (res []string) {
	out := make([]string, 0, n)
	out = append(out, "a")
	return out
}

// append(s, x...) appends a whole slice. The source is read while the
// destination is written, so append(s, s...) is refused.
// Only the length is claimed: asking about the elements as well puts three
// slices' quantified permissions in play, and the image's Z3 4.16 crashes
// on it after 57 minutes rather than answering.
// @ ensures acc(res)
// @ ensures len(res) == 2
func joined() (res []int) {
	var a []int
	a = append(a, 1)
	var b []int
	b = append(b, 2)
	return append(a, b...)
}
