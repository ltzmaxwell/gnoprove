package calm


type V struct{ F func(bool) }

func (v V) Run() {
	defer func() {
		if s, ok := recover().(interface{ Set(int) }); ok {
			s.Set(5)
		}
	}()
	v.F(false)
}
