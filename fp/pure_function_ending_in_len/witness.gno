package purelen

/*@
pure func firstlen(s []int) int
  requires reads(s) && len(s) == 1 && reads(s[0])
{
  s[0]
}
@*/

// @ invariant set(t): len(t.s) == 1 && firstlen(t.s) == t.n
type set struct {
	s []int
	n int
}

// @ ensures result != nil && owns(result.s) && len(result.s) == 1 && owns(result.s[0])
func New() *set { return &set{s: []int{0}} }

// @ requires t != nil
// @ preserves len(t.s) == 1 && owns(t.s[0])
func (t *set) Put(k int) {
	t.s[0] = k
	t.n = k
}

// @ requires t != nil
// @ preserves len(t.s) == 1 && owns(t.s[0])
// @ ensures result == 0
func (t *set) Diff() int { return t.s[0] - t.n }
