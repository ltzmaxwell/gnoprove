package num

type W struct{ P *int }

func (w W) Run() { *w.P = 5 }
