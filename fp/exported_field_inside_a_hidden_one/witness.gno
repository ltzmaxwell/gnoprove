package efih181

// @ invariant T: t.base == base{}
type T struct{ base }

type base struct{ N int }

// @ ensures result == 0
func (t *T) Get() int { return t.base.N }
