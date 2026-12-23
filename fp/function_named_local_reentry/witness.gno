package main

/*@
contract Run(ctx int)
@*/

var kept map[string]int

func box() {}

func Poke() { kept = map[string]int{"a": 7} }

// The local map shares a function's name, and fn may write it through kept.
//
// @ requires fn is Run
// @ ensures result == 0
func Bug(fn func(_ int)) int {
	box := map[string]int{"a": 0}
	kept = box
	fn(0)
	return box["a"]
}
