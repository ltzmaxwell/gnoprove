package demo

// A struct value or a named scalar stored where an interface is declared
// is boxed, at an assignment as in a literal (anylit.gno). Unboxed, the
// three shapes below were ill-typed: an ADT or an Int written to a Ref.

type boxErr struct{ code int }

func (e boxErr) Error() string { return "box" }

type codeErr byte

func (e codeErr) Error() string { return "code" }

type holder struct{ err error }

// The crypto/bech32 shape: a struct literal into an error local.
// @ ensures ok && v.code == c
func structLocal(c int) (v boxErr, ok bool) {
	var err error
	err = boxErr{code: c}
	v, ok = err.(boxErr)
	return v, ok
}

// The encoding/hex shape: a named byte converted into an error field.
// @ requires acc(h.err)
// @ ensures  acc(h.err) && h.err != nil
func scalarField(h *holder, b byte) {
	h.err = codeErr(b)
}

// The io/multi shape: a struct literal into an interface slice element.
// @ requires acc(rs) && len(rs) > 0 && acc(rs[0])
// @ ensures  acc(rs) && len(rs) > 0 && acc(rs[0]) && rs[0] != nil
func sliceElem(rs []error) {
	rs[0] = boxErr{code: 1}
}

// A declaration with an interface type boxes its initial value.
// @ ensures ok && v.code == c
func declLocal(c int) (v boxErr, ok bool) {
	var e error = boxErr{code: c}
	v, ok = e.(boxErr)
	return v, ok
}

// An explicit conversion to an interface boxes, as an assignment does.
// @ ensures res0 != nil
func convert(b byte) error {
	return error(codeErr(b))
}
