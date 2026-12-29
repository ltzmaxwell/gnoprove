package valuemethodo

type M map[string]int
// @ pure
// @ ensures result == (m == nil)
func (m M) Nil() bool { return m == nil }
// @ ensures result != nil && owns(*result)
// @ ensures !result.Nil()
func mk() *M { return new(M) }
func T1() bool { return mk().Nil() }
