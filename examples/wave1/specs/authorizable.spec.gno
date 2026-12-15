package authorizable

// @ use "std/realm"
// @ use "ownable/owner"
// @ use "bptree/map"

// @ requires o != nil && acc(Owned(o), 1/2)
// @ ensures  acc(Owned(o), 1/2)
// @ ensures  result != nil && acc(result.Ownable) && acc(result.authorized)
// @ ensures  result.Ownable == o && result.authorized != nil && acc(BTree(result.authorized))
// @ ensures  bstored(result.authorized, ownerOf(o).String()) != nil
// @ ensures  forall k string :: {bstored(result.authorized, k)} k != ownerOf(o).String() ==> bstored(result.authorized, k) == nil
func New(o *ownable.Ownable) *Authorizable

// @ requires a != nil && acc(a.Ownable, 1/2) && acc(a.authorized, 1/2)
// @ requires a.Ownable != nil && acc(Owned(a.Ownable), 1/2)
// @ requires a.authorized != nil && acc(BTree(a.authorized))
// @ requires ErrNotSuperuser != nil && ErrAlreadyInList != nil
// @ ensures  acc(a.Ownable, 1/2) && acc(a.authorized, 1/2)
// @ ensures  acc(Owned(a.Ownable), 1/2) && acc(BTree(a.authorized))
// @ ensures  result == nil ==> callerOf(rlm) == ownerOf(a.Ownable) && old(bstored(a.authorized, addr.String())) == nil && bstored(a.authorized, addr.String()) != nil
// @ ensures  result != nil ==> (forall k string :: {bstored(a.authorized, k)} bstored(a.authorized, k) == old(bstored(a.authorized, k)))
// @ ensures  forall k string :: {bstored(a.authorized, k)} k != addr.String() ==> bstored(a.authorized, k) == old(bstored(a.authorized, k))
func (a *Authorizable) AddToAuthList(_ int, rlm realm, addr address) error

// @ requires a != nil && acc(a.authorized, 1/2) && a.authorized != nil && acc(BTree(a.authorized))
// @ requires ErrAlreadyInList != nil
// @ ensures  acc(a.authorized, 1/2) && acc(BTree(a.authorized))
// @ ensures  (result == nil) == (old(bstored(a.authorized, addr.String())) == nil)
// @ ensures  bstored(a.authorized, addr.String()) != nil
// @ ensures  result != nil ==> (forall k string :: {bstored(a.authorized, k)} bstored(a.authorized, k) == old(bstored(a.authorized, k)))
// @ ensures  forall k string :: {bstored(a.authorized, k)} k != addr.String() ==> bstored(a.authorized, k) == old(bstored(a.authorized, k))
func (a *Authorizable) addToAuthList(addr address) error

// @ requires a != nil && acc(a.Ownable, 1/2) && acc(a.authorized, 3/4)
// @ requires a.Ownable != nil && acc(Owned(a.Ownable), 1/2)
// @ requires a.authorized != nil && acc(BTree(a.authorized))
// @ requires ErrNotSuperuser != nil && ErrNotInAuthList != nil
// @ ensures  acc(a.authorized, 3/4)
// @ ensures  result == nil ==> old(callerOf(rlm) == ownerOf(a.Ownable)) && old(bstored(a.authorized, addr.String())) != nil
func (a *Authorizable) DeleteFromAuthList(_ int, rlm realm, addr address) error

// @ requires a != nil && acc(a.authorized, 1/2) && a.authorized != nil && acc(BTree(a.authorized))
// @ requires ErrNotInAuthList != nil
// @ ensures  acc(a.authorized, 1/2) && acc(BTree(a.authorized))
// @ ensures  (result == nil) == (old(bstored(a.authorized, addr.String())) != nil)
// @ ensures  bstored(a.authorized, addr.String()) == nil
// @ ensures  result != nil ==> (forall k string :: {bstored(a.authorized, k)} bstored(a.authorized, k) == old(bstored(a.authorized, k)))
// @ ensures  forall k string :: {bstored(a.authorized, k)} k != addr.String() ==> bstored(a.authorized, k) == old(bstored(a.authorized, k))
func (a *Authorizable) deleteFromAuthList(addr address) error

// @ requires a != nil && acc(a.authorized, 1/4) && a.authorized != nil && acc(BTree(a.authorized), 1/4)
// @ requires ErrNotInAuthList != nil
// @ ensures  acc(a.authorized, 1/4) && acc(BTree(a.authorized), 1/4)
// @ ensures  result == nil ==> bstored(a.authorized, rlm.Address().String()) != nil
// @ ensures  bstored(a.authorized, rlm.Address().String()) == nil ==> result != nil
func (a *Authorizable) OnAuthList(_ int, rlm realm) error

// @ requires a != nil && acc(a.authorized, 1/4) && a.authorized != nil && acc(BTree(a.authorized), 1/4)
// @ requires ErrNotInAuthList != nil
// @ ensures  acc(a.authorized, 1/4) && acc(BTree(a.authorized), 1/4)
// @ ensures  result == nil ==> bstored(a.authorized, callerOf(rlm).String()) != nil
// @ ensures  bstored(a.authorized, callerOf(rlm).String()) == nil ==> result != nil
func (a *Authorizable) PreviousOnAuthList(_ int, rlm realm) error

// @ requires a != nil && acc(a.authorized, 1/4) && a.authorized != nil && acc(BTree(a.authorized), 1/4)
// @ requires ErrNotInAuthList != nil
// @ ensures  acc(a.authorized, 1/4) && acc(BTree(a.authorized), 1/4)
// @ ensures  (result == nil) == (bstored(a.authorized, caller.String()) != nil)
func (a *Authorizable) onAuthList(caller address) error

// @ requires a.authorized != nil && acc(BTree(a.authorized), 1/4)
// @ requires ErrNotInAuthList != nil
// @ ensures  acc(BTree(a.authorized), 1/4)
// @ ensures  bstored(a.authorized, rlm.Address().String()) != nil
func (a Authorizable) AssertOnAuthList(_ int, rlm realm)

// @ requires a.authorized != nil && acc(BTree(a.authorized), 1/4)
// @ requires ErrNotInAuthList != nil
// @ ensures  acc(BTree(a.authorized), 1/4)
// @ ensures  bstored(a.authorized, callerOf(rlm).String()) != nil
func (a Authorizable) AssertPreviousOnAuthList(_ int, rlm realm)
