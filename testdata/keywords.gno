package keywords

// Gno names that are Viper keywords. Each is mangled where it is emitted,
// so the file parses and every contract still names the Gno spelling.

type Set struct {
	Seq int
}

// @ requires acc(s.Seq)
// @ requires 0 <= s.Seq && s.Seq < 100
// @ ensures  acc(s.Seq) && s.Seq == old(s.Seq) + 1
func (s *Set) domain() {
	s.Seq = s.Seq + 1
}

// @ requires 0 <= result && result < 100
// @ ensures  res == result * 2
func Map(result int) (res int) {
	return result + result
}

// @ requires 0 <= n && n < 100
// @ ensures  res == n
func function(n int) (res int) {
	old := 0
	// @ invariant 0 <= old && old <= n
	for old < n {
		old = old + 1
	}
	return old
}

// @ ensures res.Seq == 7
func mk() (res Set) {
	var s Set
	s.Seq = 7
	return s
}

/*@
predicate Collection(s *Set) {
  acc(s.Seq)
}
@*/

// @ requires Collection(s)
// @ ensures  Collection(s)
func (s *Set) union() {
	// @ unfold Collection(s)
	s.Seq = 0
	// @ fold Collection(s)
}
