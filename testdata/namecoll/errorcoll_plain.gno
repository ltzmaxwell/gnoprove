package main

type E struct{}

func (e E) Error() string { return "e" }

// @ ensures len(res0) == 2
func error_Error(e error) string { return "ok" }

func F() int {
	var err error = E{}
	s := err.Error()
	if len(s) != 2 {
		panic("boom")
	}
	return len(s)
}

func main() { println(F()) }
