package num

type S struct{ N int }

func (b *S) Put(p *int) { *p = 5 }

func Do(f *S, p *int) { f.Put(p) }
