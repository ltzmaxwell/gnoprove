package box

type T struct{ n int }

func (p *T) String() string { return "t" }

type Stringer interface{ String() string }

type Addr string
