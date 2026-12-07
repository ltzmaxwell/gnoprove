package agent

// @ use "avl/set"

// @ requires m != nil && acc(m.store)
// @ ensures  acc(m.store) && m.store == nil
func (m *Whitelist) ClearAddresses()

// @ requires m != nil && acc(m.store) && (m.store != nil ==> acc(SetTree(m.store)))
// @ requires readsAll(addresses, 1/2) && len(addresses) <= cap(addresses)
// @ ensures  acc(m.store) && m.store != nil && acc(SetTree(m.store))
// @ ensures  readsAll(addresses, 1/2) && len(addresses) <= cap(addresses)
func (m *Whitelist) AddAddresses(addresses []string) {
	// @ invariant acc(m.store) && m.store != nil && acc(SetTree(m.store))
	// @ invariant readsAll(addresses, 1/2) && len(addresses) == old(len(addresses)) && len(addresses) <= cap(addresses)
	for {}
}

// @ requires m != nil && acc(m.store) && (m.store != nil ==> acc(SetTree(m.store)))
// @ ensures  acc(m.store) && (m.store != nil ==> (acc(SetTree(m.store)) && !inSet(m.store, address_XXX)))
// @ ensures  old(m.store) == nil ==> m.store == nil
func (m *Whitelist) RemoveAddress(address_XXX string)

// @ ensures result == (m.store != nil)
func (m Whitelist) HasDefinition() bool

// @ requires m.store != nil ==> acc(SetTree(m.store), 1/4)
// @ ensures  m.store != nil ==> acc(SetTree(m.store), 1/4)
// @ ensures  m.store == nil ==> !result
// @ ensures  m.store != nil ==> result == inSet(m.store, address_XXX)
func (m Whitelist) HasAddress(address_XXX string) bool
