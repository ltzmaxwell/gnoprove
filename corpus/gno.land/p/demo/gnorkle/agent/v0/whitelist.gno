package agent

import "gno.land/p/nt/avl/v0"

type Whitelist struct {
	store *avl.Tree
}

// @ use "avl/map" Whitelist

// @ requires owns(m.store)
// @ ensures  owns(m.store) && m.store == nil
func (m *Whitelist) ClearAddresses() {
	m.store = nil
}

// @ requires owns(m.store) && owns(Tree(m.store)) && ownsAll(addresses)
// @ ensures  owns(m.store) && owns(Tree(m.store))
func (m *Whitelist) AddAddresses(addresses []string) {
	if m.store == nil {
		m.store = avl.NewTree()
	}

	// @ invariant owns(m.store) && owns(Tree(m.store)) && ownsAll(addresses) && len(addresses) <= cap(addresses)
	for _, address_XXX := range addresses {
		m.store.Set(address_XXX, struct{}{})
	}
}

// @ requires owns(m.store) && owns(Tree(m.store))
// @ ensures  owns(m.store) && owns(Tree(m.store)) && ((m.store == nil) == old(m.store == nil))
func (m *Whitelist) RemoveAddress(address_XXX string) {
	if m.store == nil {
		return
	}

	m.store.Remove(address_XXX)
}

// @ ensures result == (m.store != nil)
func (m Whitelist) HasDefinition() bool {
	return m.store != nil
}

// @ requires reads(Tree(m.store))
// @ ensures  reads(Tree(m.store))
func (m Whitelist) HasAddress(address_XXX string) bool {
	if m.store == nil {
		return false
	}

	return m.store.Has(address_XXX)
}
