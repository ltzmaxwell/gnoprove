package num

type C struct{ N int }

func set(p *int) { *p = 5 }

func (c *C) Set() { set(&c.N) }
