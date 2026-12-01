package demo

// An interface value is a reference; a type assertion tests its dynamic type
// tag, which a value carries from where it was allocated.

type Dog struct{ name string }
type Cat struct{ name string }

// A typed nil *Dog stored in any asserts ok == true while res stays nil, so
// ok ==> res != nil is false in Gno; the tool is right to reject it.
// @ ensures ok ==> res != nil
func asDog(a any) (res *Dog, ok bool) {
	d, ok := a.(*Dog)
	return d, ok
}

// A fresh object knows its own type, so the assertion succeeds.
// @ ensures ok
func roundTrip() (res *Dog, ok bool) {
	var a any = &Dog{}
	d, ok := a.(*Dog)
	return d, ok
}

// A Dog is not a Cat.
// @ ensures !ok
func dogIsNotCat() (res *Cat, ok bool) {
	var a any = &Dog{}
	c, ok := a.(*Cat)
	return c, ok
}

// @ ensures res == 1 || res == 2 || res == 0
func which(a any) (res int) {
	switch a.(type) {
	case *Dog:
		res = 1
	case *Cat:
		res = 2
	default:
		res = 0
	}
	return res
}

// A type with no name of its own -- a map, a slice, an anonymous
// interface -- gets a tag minted from the type as go/types prints it.
// Nothing is ever boxed under such a tag, so the test is unknown rather
// than false: both branches are real and both get proved. What cannot be
// proved is which one runs, and that is what a dynamic type the model
// cannot see honestly is.
// @ ensures res0 == 1 || res0 == 2 || res0 == 3 || res0 == 0
func shapeOf(a any) int {
	switch a.(type) {
	case map[string]int:
		return 1
	case []byte:
		return 2
	case interface{ Len() int }:
		return 3
	}
	return 0
}

// Two spellings of one anonymous interface get one tag, so the second
// case is the same test as the first and cannot add a new answer.
// @ ensures res0 == 1 || res0 == 0
func oneTagPerType(a any) int {
	switch a.(type) {
	case interface{ Len() int }:
		return 1
	case interface{ Len() int }:
		return 1
	}
	return 0
}

// `case nil:` is not a type but the absence of one, which the prelude
// already says: typeOf(null) == 0, and no type is tagged 0.
// @ ensures a == nil ==> res0 == 1
func nilCase(a any) int {
	switch a.(type) {
	case nil:
		return 1
	case *Dog:
		return 2
	}
	return 0
}
