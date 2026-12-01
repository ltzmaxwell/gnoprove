package bytesref // import "example.com/bytesref"

// The comment after the package clause is not part of the name: read as
// one, every struct here looked foreign, and its sliced array field was
// declared a sequence while the slicing read it as a header.
type buf struct {
	d [8]byte
	n int
}

// @ requires acc(b.d) && acc(b.n)
// @ ensures  acc(b.d) && acc(b.n)
func head(b *buf) []byte { return b.d[:] }

// @ requires acc(b.d) && acc(b.n)
// @raw requires b.buf_d.slice_len == 8 && acc(aloc(b.buf_d.slice_arr, b.buf_d.slice_off + 4).elem_Int)
func set(b *buf) {
	s := b.d[4:]
	s[0] = 7
}
