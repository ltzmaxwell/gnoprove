// PKGPATH: gno.land/p/gnoprove/fixtures/launderattack

package launderattack

// Victim is an object a realm may hand out; its stamp is the realm that
// allocated it.
type Victim struct {
	Field int64
}

// Holder is the own receiver in the method fixture.
type Holder struct {
	Marker int64
}

// TamperDirect writes through the pointer it is handed, under the caller
// ctx (gnoprove-realms.md section 6, row 7).
func TamperDirect(o *Victim, s int64) {
	o.Field = s
}

// Tamper writes through its argument under the caller ctx; the receiver
// does not borrow (row 6).
func (h Holder) Tamper(o *Victim, s int64) {
	o.Field = s
}

// Peek only reads its argument, so a caller need not assert (row 7).
func Peek(o *Victim) int64 {
	return o.Field
}

// Fill writes the receiver it is handed (an own object).
func Fill(h *Holder, s int64) {
	h.Marker = s
}
