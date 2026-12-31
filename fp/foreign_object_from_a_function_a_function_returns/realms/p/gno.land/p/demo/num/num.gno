package num

type Box struct{ N int }

type Maker func() func() *Box

func (m Maker) Set() { m()().N = 5 }
