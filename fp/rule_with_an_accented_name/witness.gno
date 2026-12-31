package accented

// @ invariant set: é.m != nil && len(é.m) == é.n
type set struct {
	m map[string]int
	n int
}

func New() *set { return &set{m: map[string]int{}} }

// @ requires t.n < 100
func (t *set) Put(k string) {
	if _, ok := t.m[k]; !ok {
		t.m[k] = 1
		t.n++
	}
}

// @ requires t != nil
// @ ensures result == 0
func (t *set) Diff() int { return len(t.m) - t.n }
