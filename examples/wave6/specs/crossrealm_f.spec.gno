package crossrealm_f

// @ ensures result != nil && acc(result.Key) && acc(result.Value) && result.Key == key && result.Value == value
func NewEntry(key string, value int) *Entry

// @ requires ownsAll(entries)
// @ ensures  ownsAll(entries) && len(entries) == old(len(entries)) + 1 && entries[old(len(entries))] == e
func Add(cur realm, e *Entry)

// @ requires ownsAll(entries) && owned(entries) && len(entries) <= 1
// @ requires len(entries) == 1 ==> entries[0] != nil && reads(entries[0].Key, 1/4)
// @ ensures  ownsAll(entries) && owned(entries)
// @ ensures  result != nil ==> len(entries) == old(len(entries)) - 1
// @ ensures  result == nil ==> len(entries) == old(len(entries))
func Remove(cur realm, key string) *Entry {
	// @ invariant entries == old(entries) && ownsAll(entries) && owned(entries) && len(entries) == old(len(entries)) && len(entries) <= 1
	// @ invariant len(entries) == 1 ==> entries[0] != nil && reads(entries[0].Key, 1/4)
	for {
	}
}

// @ requires readsAll(entries, 1/2) && len(entries) <= 1
// @ requires len(entries) == 1 ==> entries[0] != nil && reads(entries[0].Key, 1/4)
// @ ensures  readsAll(entries, 1/2)
// @ ensures  len(entries) == 1 ==> entries[0] != nil && reads(entries[0].Key, 1/4)
func Get(key string) *Entry {
	// @ invariant entries == old(entries) && readsAll(entries, 1/2) && len(entries) == old(len(entries)) && len(entries) <= 1
	// @ invariant len(entries) == 1 ==> entries[0] != nil && reads(entries[0].Key, 1/4)
	for {
	}
}

// @ requires reads(entries, 1/4)
// @ ensures  reads(entries, 1/4) && result == len(entries) && result >= 0
func Len() int
