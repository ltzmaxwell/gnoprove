package num

type Box struct{ n int }

func (b *Box) Do(h func() *int) { *h() = 5 }
