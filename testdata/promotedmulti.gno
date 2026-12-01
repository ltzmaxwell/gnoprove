package promotedmulti

// f(g()) passes all of g's results; here through a promoted method, the
// p/demo/flow shape `n, err = r.IO(r.Reader.Read(p))`.
type Monitor struct {
	bytes int
}

func (m *Monitor) IO(n int, err error) (int, error) {
	m.bytes += n
	return n, err
}

type Source struct {
	data []byte
}

func (s *Source) Read(p []byte) (int, error) {
	return len(p), nil
}

type Reader struct {
	src *Source
	*Monitor
}

func (r *Reader) Read(p []byte) (n int, err error) {
	if len(p) > 0 {
		n, err = r.IO(r.src.Read(p))
	}
	return
}

func pair() (int, int) { return 1, 2 }

func add(a, b int) int { return a + b }

func three() int { return add(pair()) }
