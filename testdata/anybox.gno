package anybox

type T struct{ n int }
type U struct{ s string }

// any(result) on a struct value boxes it (box_T), not the bare ADT, so it
// compares against an interface Ref without a type mismatch.
// @ ensures any(result) == boxed
func Unbox(boxed any) T { return boxed.(T) }

// @ ensures any(result) == boxed
func UnboxU(boxed any) U { return boxed.(U) }
