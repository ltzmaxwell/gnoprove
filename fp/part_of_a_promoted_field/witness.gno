package promoted

type Limits struct{ Day [2]int }

type Account struct{ *Limits }

// @ ensures result == 1
func First() int {
	a := Account{&Limits{Day: [2]int{1, 2}}}
	a.Day[0] = 7
	return a.Day[0]
}
