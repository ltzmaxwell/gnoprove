// PKGPATH: gno.land/p/gnoprove/fixtures/ownresultwriter

package ownresultwriter

// Slot is an object the /p/ writer writes through under the caller ctx.
type Slot struct {
	V int64
}

// Write writes through the pointer it is handed (row 7), so a caller that
// hands another realm's object owes `rlm(s) == 1`; the writer itself only
// needs permission to the slot it writes (T122 round 5).
// @ requires owns(s.V)
// @ ensures owns(s.V)
func Write(s *Slot) {
	s.V = 1
}
