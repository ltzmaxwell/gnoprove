package p_closurecap

// @ requires inn != nil
// @ ensures  true
func Outer(inn *Inner, count int, fn func(i int) bool) bool

// @ requires in != nil
// @ ensures  true
func (in *Inner) loop(count int, cb func(i int) bool)

// @ ensures result != nil
func MakeCounter(start int) func() int
