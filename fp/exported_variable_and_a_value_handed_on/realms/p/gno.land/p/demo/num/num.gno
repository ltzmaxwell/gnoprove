package num

type Box struct{ n int }

type Runner interface{ Run() }

type W struct{ P *int }

func (w W) Run() { *w.P = 5 }

func (b *Box) Do(r Runner) { r.Run() }
