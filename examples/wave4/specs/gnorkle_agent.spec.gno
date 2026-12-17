package agent

// @ use "avl/set"

// @ requires m != nil && acc(m.store)
// @ ensures  acc(m.store) && m.store == nil
func (m *Whitelist) ClearAddresses()

// @ requires m != nil && acc(m.store) && (m.store != nil ==> acc(SetTree(m.store)))
// @ requires readsAll(addresses, 1/2) && len(addresses) <= cap(addresses)
// @ ensures  acc(m.store) && m.store != nil && acc(SetTree(m.store))
// @ ensures  readsAll(addresses, 1/2) && len(addresses) <= cap(addresses)
// @ ensures  view(addresses) == old(view(addresses))
// @ ensures  forall j int :: {old(view(addresses))[j]} 0 <= j && j < len(addresses) ==> inSet(m.store, old(view(addresses))[j])
// @ ensures  old(m.store) != nil ==> (forall k string :: {inSet(m.store, k)} old(inSet(m.store, k)) ==> inSet(m.store, k))
// @ ensures  old(m.store) != nil ==> setSize(m.store) >= old(setSize(m.store))
func (m *Whitelist) AddAddresses(addresses []string) {
	// @ invariant acc(m.store) && m.store != nil && acc(SetTree(m.store))
	// @ invariant readsAll(addresses, 1/2) && len(addresses) == old(len(addresses)) && len(addresses) <= cap(addresses)
	// @ invariant view(addresses) == old(view(addresses))
	// @ invariant 0 <= i_range && i_range <= len(addresses)
	// @ invariant forall j int :: {old(view(addresses))[j]} 0 <= j && j < i_range ==> inSet(m.store, old(view(addresses))[j])
	// @ invariant old(m.store) != nil ==> (forall k string :: {inSet(m.store, k)} old(inSet(m.store, k)) ==> inSet(m.store, k))
	// @ invariant old(m.store) != nil ==> setSize(m.store) >= old(setSize(m.store))
	for {}
}

// @ requires m != nil && acc(m.store) && (m.store != nil ==> acc(SetTree(m.store)))
// @ ensures  acc(m.store) && (m.store != nil ==> acc(SetTree(m.store)))
// @ ensures  (m.store == nil) == (old(m.store) == nil)
// @ ensures  m.store != nil ==> !inSet(m.store, address_XXX)
// @ ensures  m.store != nil ==> (forall k string :: {inSet(m.store, k)} k != address_XXX ==> inSet(m.store, k) == old(inSet(m.store, k)))
// @ ensures  m.store != nil ==> setSize(m.store) == old(setSize(m.store)) - ite(old(inSet(m.store, address_XXX)), 1, 0)
func (m *Whitelist) RemoveAddress(address_XXX string)

// @ ensures result == (m.store != nil)
func (m Whitelist) HasDefinition() bool

// @ requires m.store != nil ==> acc(SetTree(m.store), 1/4)
// @ ensures  m.store != nil ==> acc(SetTree(m.store), 1/4)
// @ ensures  m.store == nil ==> !result
// @ ensures  m.store != nil ==> result == inSet(m.store, address_XXX)
func (m Whitelist) HasAddress(address_XXX string) bool
