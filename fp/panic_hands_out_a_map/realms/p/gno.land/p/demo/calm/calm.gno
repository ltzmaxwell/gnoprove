package calm


type V struct{ F func(bool) }

func (v V) Run() {
	defer func() {
		if s, ok := recover().(map[string]int); ok {
			s["a"] = 5
		}
	}()
	v.F(false)
}
