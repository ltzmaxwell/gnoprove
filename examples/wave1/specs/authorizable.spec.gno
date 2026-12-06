package authorizable

// @ use "std/realm"
// @ use "ownable/owner"
// @ use "bptree/map"

// @ requires o != nil && acc(Owned(o), 1/2)
// @ ensures  acc(Owned(o), 1/2)
// @ ensures  result != nil && acc(result.Ownable) && acc(result.authorized)
// @ ensures  result.Ownable == o && result.authorized != nil && acc(BTree(result.authorized))
func New(o *ownable.Ownable) *Authorizable

// @ requires a != nil && acc(a.Ownable, 1/2) && acc(a.authorized, 1/2)
// @ requires a.Ownable != nil && acc(Owned(a.Ownable), 1/2)
// @ requires a.authorized != nil && acc(BTree(a.authorized))
// @ ensures  acc(a.Ownable, 1/2) && acc(a.authorized, 1/2)
// @ ensures  acc(Owned(a.Ownable), 1/2) && acc(BTree(a.authorized))
// @ ensures  result == nil ==> callerOf(rlm) == ownerOf(a.Ownable)
func (a *Authorizable) AddToAuthList(_ int, rlm realm, addr address) error

// @ requires a != nil && acc(a.authorized, 1/2) && a.authorized != nil && acc(BTree(a.authorized))
// @ ensures  acc(a.authorized, 1/2) && acc(BTree(a.authorized))
func (a *Authorizable) addToAuthList(addr address) error

// @ requires a != nil && acc(a.Ownable, 1/2) && acc(a.authorized, 3/4)
// @ requires a.Ownable != nil && acc(Owned(a.Ownable), 1/2)
// @ requires a.authorized != nil && acc(BTree(a.authorized))
// @ ensures  acc(a.authorized, 3/4)
// @ ensures  result == nil ==> old(callerOf(rlm) == ownerOf(a.Ownable))
func (a *Authorizable) DeleteFromAuthList(_ int, rlm realm, addr address) error

// @ requires a != nil && acc(a.authorized, 1/2) && a.authorized != nil && acc(BTree(a.authorized))
// @ ensures  acc(a.authorized, 1/2) && acc(BTree(a.authorized))
func (a *Authorizable) deleteFromAuthList(addr address) error

// @ requires a != nil && acc(a.authorized, 1/4) && a.authorized != nil && acc(BTree(a.authorized), 1/4)
// @ ensures  acc(a.authorized, 1/4) && acc(BTree(a.authorized), 1/4)
func (a *Authorizable) OnAuthList(_ int, rlm realm) error

// @ requires a != nil && acc(a.authorized, 1/4) && a.authorized != nil && acc(BTree(a.authorized), 1/4)
// @ ensures  acc(a.authorized, 1/4) && acc(BTree(a.authorized), 1/4)
func (a *Authorizable) PreviousOnAuthList(_ int, rlm realm) error

// @ requires a != nil && acc(a.authorized, 1/4) && a.authorized != nil && acc(BTree(a.authorized), 1/4)
// @ ensures  acc(a.authorized, 1/4) && acc(BTree(a.authorized), 1/4)
func (a *Authorizable) onAuthList(caller address) error

// @ requires a.authorized != nil && acc(BTree(a.authorized), 1/4)
// @ ensures  acc(BTree(a.authorized), 1/4)
func (a Authorizable) AssertOnAuthList(_ int, rlm realm)

// @ requires a.authorized != nil && acc(BTree(a.authorized), 1/4)
// @ ensures  acc(BTree(a.authorized), 1/4)
func (a Authorizable) AssertPreviousOnAuthList(_ int, rlm realm)
