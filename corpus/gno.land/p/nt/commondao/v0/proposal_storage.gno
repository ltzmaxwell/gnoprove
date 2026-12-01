// Verbatim from gno.land/p/nt/commondao/v0: one bptree map keyed by ID text.
package commondao

import (
	"gno.land/p/nt/bptree/v0"
	"gno.land/p/nt/seqid/v0"
)

// @ use "bptree/map"

/*@
// seqid.ID.String turns an ID into its decimal text, reading nothing, so a
// specification may name it. Nothing is claimed about the text itself.
assume pure func (i seqid.ID) String() string

// A proposal iterator: shown each proposal and answering whether to stop. It
// is given no permission on the storage, so it cannot disturb it.
contract StorageVisitor(p *Proposal) bool
@*/

// newProposalStorage creates a new proposal storage.
// @ ensures owns(result.storage) && BTree(result.storage) && result.storage.fanout == 32
func newProposalStorage() *proposalStorage {
	return &proposalStorage{bptree.NewBPTree32()}
}

// proposalStorage stores proposals indexed by ID.
type proposalStorage struct {
	storage *bptree.BPTree // string(proposal ID) -> *Proposal
}

// Get returns a proposal or nil when proposal doesn't exist.
// @ requires reads(BTree(s.storage), wildcard)
// @ ensures  reads(BTree(s.storage), wildcard)
// @ ensures  bstored(s.storage, makeProposalKey(id)) == nil ==> result == nil
// @ ensures  result != nil ==> bstored(s.storage, makeProposalKey(id)) != nil
func (s proposalStorage) Get(id uint64) *Proposal {
	if v := s.storage.Get(makeProposalKey(id)); v != nil {
		return v.(*Proposal)
	}
	return nil
}

// Add adds a proposal to the storage.
// @ requires owns(BTree(s.storage))
// @ ensures  owns(BTree(s.storage))
// @ ensures  p != nil ==> bstored(s.storage, bkeyOf(s.storage, p)) == p
// @ ensures  for each k, x in s.storage where x != p: x == old(x)
func (s *proposalStorage) Add(p *Proposal) {
	if p == nil {
		return
	}

	s.storage.Set(makeProposalKey(p.ID()), p)
}

// Remove removes a proposal from the storage.
// @ requires owns(BTree(s.storage))
// @ ensures  owns(BTree(s.storage))
// @ ensures  for each k, x in s.storage where x != nil: x == old(x)
func (s *proposalStorage) Remove(id uint64) {
	s.storage.Remove(makeProposalKey(id))
}

// Size returns the number of proposals that the storage contains.
// @ requires reads(BTree(s.storage), wildcard)
func (s proposalStorage) Size() int {
	return s.storage.Size()
}

// Iterate iterates proposals.
// @ requires reads(BTree(s.storage), wildcard)
// @ requires fn is StorageVisitor
func (s proposalStorage) Iterate(offset, count int, reverse bool, fn func(*Proposal) bool) bool {
	cb := func(_ string, v any) bool { return fn(v.(*Proposal)) }

	if reverse {
		return s.storage.ReverseIterateByOffset(offset, count, cb)
	}
	return s.storage.IterateByOffset(offset, count, cb)
}

// makeProposalKey is a proposal's storage key: the decimal text of its ID.
// @ pure
func makeProposalKey(id uint64) string {
	return seqid.ID(id).String()
}
