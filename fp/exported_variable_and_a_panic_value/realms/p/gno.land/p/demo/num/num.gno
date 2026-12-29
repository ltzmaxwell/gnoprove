package num

type Box struct{ n int }

type Runner interface{ Run() }

type W struct{ P *int }

func (w W) Run() { panic(w.P) }

func (b *Box) Do(r Runner) {
	defer func() {
		if p, ok := recover().(*int); ok {
			*p = 5
		}
	}()
	r.Run()
}
