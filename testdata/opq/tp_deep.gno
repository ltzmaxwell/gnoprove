package tp_deep

// @ use "avl/map" storage
// @ use "std/address"

import (
	"errors"

	"gno.land/p/nt/avl/v0"
	"gno.land/p/nt/grc721/v0"
)

const Kind = "enumerable"

// NewEnumerable attaches an enumerable extension and registers it as a core
// Extension. Attach it before the first mint so every token is indexed.
// @ requires coreLedger != nil
// @ ensures  result != nil && result2 != nil
// @ ensures  result.st == result2.st && result.core == result2.core
func NewEnumerable(coreLedger *grc721.PrivateLedger) (*Enumerable, *Ledger) {
	if coreLedger == nil {
		panic("enumerable: nil core ledger")
	}

	st := &storage{}
	core := coreLedger.ReadToken()
	led := &Ledger{core: core, st: st}
	coreLedger.RegisterExtension(led)

	return &Enumerable{core: core, st: st}, led
}

// @ ensures result == Kind
func (e *Enumerable) ExtensionKind() string {
	return Kind
}

// @ requires reads(e.core)
// @ ensures  reads(e.core) && result == e.core.ID()
func (e *Enumerable) TokenID() string {
	return e.core.ID()
}

// @ requires reads(e.st) && reads(e.st.allTokens)
// @ ensures  reads(e.st) && reads(e.st.allTokens)
// @ ensures  result == len(e.st.allTokens)
func (e *Enumerable) TotalSupply() int64 {
	return int64(len(e.st.allTokens))
}

// @ requires reads(e.st) && reads(e.st.allTokens)
// @ ensures  reads(e.st) && reads(e.st.allTokens)
// @ ensures  (index < 0 || index >= len(e.st.allTokens)) ==> result == "" && result2 != nil
// @ ensures  (index >= 0 && index < len(e.st.allTokens)) ==> result2 == nil && result == e.st.allTokens[index]
func (e *Enumerable) TokenByIndex(index int64) (grc721.TokenID, error) {
	if index < 0 || index >= int64(len(e.st.allTokens)) {
		return "", ErrIndexOutOfRange
	}

	return e.st.allTokens[index], nil
}

// @ requires reads(e.st) && reads(e.st.owned)
// @ ensures  reads(e.st) && reads(e.st.owned)
// @ ensures  result2 != nil ==> result == ""
// @ ensures  result2 == nil ==> result == e.ownedList(owner).ids[index]
func (e *Enumerable) TokenOfOwnerByIndex(owner address, index int64) (grc721.TokenID, error) {
	list := e.ownedList(owner)
	if list == nil || index < 0 || index >= int64(len(list.ids)) {
		return "", ErrIndexOutOfRange
	}

	return list.ids[index], nil
}

// @ requires reads(e.st) && reads(e.st.owned)
// @ ensures  reads(e.st) && reads(e.st.owned)
// @ ensures  result == nil <==> e.st.owned.Get(owner.String()) == nil
func (e *Enumerable) ownedList(owner address) *tokenList {
	v := e.st.owned.Get(owner.String())
	if v == nil {
		return nil
	}

	return v.(*tokenList)
}

// @ ensures result == Kind
func (led *Ledger) ExtensionKind() string { return Kind }

// A mint indexes the id in the all list and in its owner's list.
// @ requires owns(led.st.allTokens) && owns(led.st.allIndex) && owns(led.st.owned) && owns(led.st.ownedIndex) && owns(led.st.owner)
// @ ensures  owns(led.st.allTokens) && owns(led.st.allIndex) && owns(led.st.owned) && owns(led.st.ownedIndex) && owns(led.st.owner)
// @ ensures  led.st.owner.Get(tid.String()) == any(to) && led.st.allIndex.Get(tid.String()) != nil
// @ ensures  led.st.ownedIndex.Get(tid.String()) != nil
func (led *Ledger) OnMint(to address, tid grc721.TokenID) {
	led.addToAll(tid)
	led.addToOwner(to, tid)
}

// A transfer moves the id between the two owner lists; the all list stands.
// @ requires owns(led.st.allTokens) && owns(led.st.allIndex) && owns(led.st.owned) && owns(led.st.ownedIndex) && owns(led.st.owner)
// @ ensures  owns(led.st.allTokens) && owns(led.st.allIndex) && owns(led.st.owned) && owns(led.st.ownedIndex) && owns(led.st.owner)
// @ ensures  led.st.owner.Get(tid.String()) == any(to) && led.st.allTokens == old(led.st.allTokens)
// @ ensures  led.st.ownedIndex.Get(tid.String()) != nil
func (led *Ledger) OnTransfer(from, to address, tid grc721.TokenID) {
	led.removeFromOwner(from, tid)
	led.addToOwner(to, tid)
}

// A burn drops the id from every index and from its owner's list.
// @ requires owns(led.st.allTokens) && owns(led.st.allIndex) && owns(led.st.owned) && owns(led.st.ownedIndex) && owns(led.st.owner)
// @ ensures  owns(led.st.allTokens) && owns(led.st.allIndex) && owns(led.st.owned) && owns(led.st.ownedIndex) && owns(led.st.owner)
// @ ensures  led.st.owner.Get(tid.String()) == nil && led.st.allIndex.Get(tid.String()) == nil
// @ ensures  led.st.ownedIndex.Get(tid.String()) == nil
func (led *Ledger) OnBurn(tid grc721.TokenID) {
	if v := led.st.owner.Get(tid.String()); v != nil {
		led.removeFromOwner(v.(address), tid)
	}

	led.removeFromAll(tid)
}

// @ requires owns(led.st.allTokens) && owns(led.st.allIndex)
// @ ensures  owns(led.st.allTokens) && owns(led.st.allIndex)
// @ ensures  led.st.allIndex.Get(tid.String()) != nil && led.st.allTokens[len(led.st.allTokens)-1] == tid
func (led *Ledger) addToAll(tid grc721.TokenID) {
	led.st.allIndex.Set(tid.String(), len(led.st.allTokens))
	led.st.allTokens = append(led.st.allTokens, tid)
}

// Swap-and-pop: move the last id into the freed slot, then truncate.
// @ requires owns(led.st.allTokens) && owns(led.st.allIndex)
// @ ensures  owns(led.st.allTokens) && owns(led.st.allIndex)
// @ ensures  led.st.allIndex.Get(tid.String()) == nil
func (led *Ledger) removeFromAll(tid grc721.TokenID) {
	tidStr := tid.String()

	v := led.st.allIndex.Get(tidStr)
	if v == nil {
		return
	}

	idx := v.(int)

	last := len(led.st.allTokens) - 1
	if idx != last {
		moved := led.st.allTokens[last]
		led.st.allTokens[idx] = moved
		led.st.allIndex.Set(moved.String(), idx)
	}

	led.st.allTokens = led.st.allTokens[:last]

	led.st.allIndex.Remove(tidStr)
}

// @ requires owns(led.st.owned) && owns(led.st.ownedIndex) && owns(led.st.owner)
// @ ensures  owns(led.st.owned) && owns(led.st.ownedIndex) && owns(led.st.owner)
// @ ensures  led.st.owner.Get(tid.String()) == any(owner) && led.st.ownedIndex.Get(tid.String()) != nil
func (led *Ledger) addToOwner(owner address, tid grc721.TokenID) {
	ownerStr := owner.String()

	var list *tokenList
	if v := led.st.owned.Get(ownerStr); v != nil {
		list = v.(*tokenList)
	} else {
		list = &tokenList{}
		led.st.owned.Set(ownerStr, list)
	}

	led.st.ownedIndex.Set(tid.String(), len(list.ids))
	list.ids = append(list.ids, tid)
	led.st.owner.Set(tid.String(), owner)
}

// Swap-and-pop within the owner list; drops the owner entry when it empties.
// @ requires owns(led.st.owned) && owns(led.st.ownedIndex) && owns(led.st.owner)
// @ ensures  owns(led.st.owned) && owns(led.st.ownedIndex) && owns(led.st.owner)
// @ ensures  led.st.owner.Get(tid.String()) == nil && led.st.ownedIndex.Get(tid.String()) == nil
func (led *Ledger) removeFromOwner(owner address, tid grc721.TokenID) {
	ownerStr := owner.String()

	v := led.st.owned.Get(ownerStr)
	if v == nil {
		return
	}

	list := v.(*tokenList)
	tidStr := tid.String()

	iv := led.st.ownedIndex.Get(tidStr)
	if iv == nil {
		return
	}

	idx := iv.(int)

	last := len(list.ids) - 1
	if idx != last {
		moved := list.ids[last]
		list.ids[idx] = moved
		led.st.ownedIndex.Set(moved.String(), idx)
	}

	list.ids = list.ids[:last]

	led.st.ownedIndex.Remove(tidStr)

	if len(list.ids) == 0 {
		led.st.owned.Remove(ownerStr)
	}

	led.st.owner.Remove(tidStr)
}

var ErrIndexOutOfRange = errors.New("index out of range")

// Stored by pointer so in-place swap-and-pop updates persist.
type tokenList struct {
	ids []grc721.TokenID
}

type storage struct {
	allTokens  []grc721.TokenID
	allIndex   avl.Tree // grc721.TokenID -> int (position in allTokens)
	owned      avl.Tree // owner address -> *tokenList
	ownedIndex avl.Tree // grc721.TokenID -> int (position within its owner list)
	owner      avl.Tree // grc721.TokenID -> owner address
}

type Enumerable struct {
	core *grc721.Token
	st   *storage
}

type Ledger struct {
	core *grc721.Token
	st   *storage
}

var _ grc721.Extension = (*Ledger)(nil)

var _ grc721.ExtensionView = (*Enumerable)(nil)
