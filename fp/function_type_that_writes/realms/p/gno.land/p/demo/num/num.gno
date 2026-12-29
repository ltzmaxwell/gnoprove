package num

type Fn func()

func (b Fn) Put(p *int) { *p = 5 }
