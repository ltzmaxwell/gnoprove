package main

type E struct{}

func (e E) Error() string { return "e" }

type J interface{ error }

// @ ensures len(res0) == 2
func error_Error(e error) string { return "ok" }

func F() int {
	var j J = E{}
	s := j.Error()
	if len(s) != 2 {
		panic("boom")
	}
	return len(s)
}

func main() { println(F()) }
