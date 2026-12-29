package num

func MkPut() func(*int) { return func(p *int) { *p = 5 } }
