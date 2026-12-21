package pausable

// @ use "std/realm"
// @ use "ownable/owner"

// @ ensures result != nil && acc(result.o) && acc(result.paused)
// @ ensures result.o == ownable && !result.paused
func NewFromOwnable(ownable *ownable.Ownable) *Pausable

// @ ensures result == p.paused
func (p Pausable) IsPaused() bool

// @ requires p != nil && acc(p.o, 1/2) && acc(p.paused)
// @ requires p.o != nil ==> acc(Owned(p.o), 1/2)
// @ requires ownable.ErrUnauthorized != nil
// @ ensures  acc(p.o, 1/2) && acc(p.paused)
// @ ensures  p.o != nil ==> acc(Owned(p.o), 1/2)
// @ ensures  result == nil ==> p.o != nil && callerOf(rlm) == ownerOf(p.o) && p.paused
// @ ensures  p.paused != old(p.paused) ==> result == nil && p.o != nil && callerOf(rlm) == ownerOf(p.o) && p.paused
// @ ensures  result != nil ==> p.paused == old(p.paused)
func (p *Pausable) Pause(_ int, rlm realm) error

// @ requires p != nil && acc(p.o, 1/2) && acc(p.paused)
// @ requires p.o != nil ==> acc(Owned(p.o), 1/2)
// @ requires ownable.ErrUnauthorized != nil
// @ ensures  acc(p.o, 1/2) && acc(p.paused)
// @ ensures  p.o != nil ==> acc(Owned(p.o), 1/2)
// @ ensures  result == nil ==> p.o != nil && callerOf(rlm) == ownerOf(p.o) && !p.paused
// @ ensures  p.paused != old(p.paused) ==> result == nil && p.o != nil && callerOf(rlm) == ownerOf(p.o) && !p.paused
// @ ensures  result != nil ==> p.paused == old(p.paused)
func (p *Pausable) Unpause(_ int, rlm realm) error

// @ requires p != nil && acc(p.o, 1/4)
// @ ensures  acc(p.o, 1/4) && result == p.o
func (p *Pausable) Ownable() *ownable.Ownable
