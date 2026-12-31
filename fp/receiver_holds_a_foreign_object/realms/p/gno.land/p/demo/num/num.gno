package num

type S struct{ N int }

func (b *S) Put(p *int) { *p = 5 }

type H struct{ B *S }

func (h *H) Do(p *int) { h.B.Put(p) }
