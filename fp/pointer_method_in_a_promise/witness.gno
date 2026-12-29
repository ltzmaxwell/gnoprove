package witness

type M map[string]int

// @ pure
// @ ensures result == (m == nil)
func (m *M) IsNil() bool { return m == nil }

type S struct{ m M }

// s.m.IsNil() asks about the address of the field, which is never nil.
//
// @ preserves s != nil && acc(s.m)
// @ ensures   result == s.m.IsNil()
func Empty(s *S) bool { return s.m == nil }
