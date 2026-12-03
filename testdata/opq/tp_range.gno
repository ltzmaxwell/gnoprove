package tp_range

type I interface{ M() }

type T struct{ n int }

func (t *T) M() { t.n = 7 }

type Feed struct{ tasks []I }

// @ ensures res0 == 1
func Run(f *Feed) int {
	for _, task := range f.tasks {
		task.M()
	}
	return f.tasks[0].(*T).n
}

// @ ensures res0 == 1
func One() int { return 1 }
