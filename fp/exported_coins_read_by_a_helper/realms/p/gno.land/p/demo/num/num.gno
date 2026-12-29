package num

type W struct{ P *int64 }

func (w W) Run() { *w.P = 7 }
