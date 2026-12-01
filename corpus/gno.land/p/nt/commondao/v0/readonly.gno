// Verbatim from gno.land/p/nt/commondao/v0: a live view, given read shares only.
package commondao

import (
	"time"

	"gno.land/p/nt/addrset/v0"
)

// ReadonlyCommonDAO is a read only view of a CommonDAO. It exposes only
// read side methods, holds the *CommonDAO in an unexported field, and every
// reachable value is itself readonly or a copy — so cross-realm holders
// cannot mutate the DAO through it. Views are live handles, not snapshots.
//
// This is the only safe handle to a DAO across a realm boundary: hosting
// realms must never return the *CommonDAO itself.
type ReadonlyCommonDAO struct {
	dao *CommonDAO
}

/*@
// addrset's Readonly wraps the same set: it allocates a view over the receiver
// and reads nothing else, so a specification may name the set it views.
assume func (s *addrset.Set) Readonly() *addrset.ReadonlySet
  ensures acc(result.set, wildcard) && result.set == s

// Two visitors a caller hands to the view: each is passed a live view of one
// record and given no permission on the records behind it, so it can only look.
contract ChildVisitor(dao ReadonlyCommonDAO) bool

contract ProposalVisitor(proposal ReadonlyProposal) bool
@*/

// Readonly returns a read only view of the DAO.
// @ ensures result.dao == dao
func (dao *CommonDAO) Readonly() ReadonlyCommonDAO {
	return ReadonlyCommonDAO{dao}
}

// ID returns DAO's unique identifier.
// @ requires reads(r.dao.id, wildcard)
// @ ensures  reads(r.dao.id, wildcard) && result == r.dao.id
func (r ReadonlyCommonDAO) ID() uint64 {
	return r.dao.id
}

// Name returns DAO's name.
// @ requires reads(r.dao.name, wildcard)
// @ ensures  reads(r.dao.name, wildcard) && result == r.dao.name
func (r ReadonlyCommonDAO) Name() string {
	return r.dao.name
}

// Purpose returns DAO's purpose (part of the Charter).
// @ requires reads(r.dao.purpose, wildcard)
// @ ensures  reads(r.dao.purpose, wildcard) && result == r.dao.purpose
func (r ReadonlyCommonDAO) Purpose() string {
	return r.dao.purpose
}

// Description returns DAO's description.
// @ requires reads(r.dao.description, wildcard)
// @ ensures  reads(r.dao.description, wildcard) && result == r.dao.description
func (r ReadonlyCommonDAO) Description() string {
	return r.dao.description
}

// Address returns the DAO's treasury address, or empty when unset.
// @ requires reads(r.dao.addr, wildcard)
// @ ensures  reads(r.dao.addr, wildcard) && result == r.dao.addr
func (r ReadonlyCommonDAO) Address() address {
	return r.dao.addr
}

// IsDeleted returns true when DAO has been soft deleted.
// @ requires reads(r.dao.deleted, wildcard)
// @ ensures  reads(r.dao.deleted, wildcard) && result == r.dao.deleted
func (r ReadonlyCommonDAO) IsDeleted() bool {
	return r.dao.deleted
}

// IsTreasuryFrozen checks if the DAO's treasury is frozen.
// @ requires reads(r.dao.treasuryFrozen, wildcard)
// @ ensures  reads(r.dao.treasuryFrozen, wildcard) && result == r.dao.treasuryFrozen
func (r ReadonlyCommonDAO) IsTreasuryFrozen() bool {
	return r.dao.treasuryFrozen
}

// Council returns a read only view of the DAO council.
// @ requires reads(r.dao.council, wildcard)
// @ ensures  reads(r.dao.council, wildcard) && result.set == old(r.dao.council)
func (r ReadonlyCommonDAO) Council() *addrset.ReadonlySet {
	return r.dao.council.Readonly()
}

// HasKind checks if a proposal kind is registered on the DAO.
// @ requires reads(r.dao.id, wildcard) && reads(r.dao.name, wildcard) && reads(r.dao.description, wildcard) && reads(r.dao.purpose, wildcard) && reads(r.dao.addr, wildcard) && reads(r.dao.parent, wildcard) && reads(r.dao.children, wildcard) && reads(r.dao.council, wildcard) && reads(r.dao.genID, wildcard) && reads(r.dao.kinds, wildcard) && reads(r.dao.activeProposals, wildcard) && reads(r.dao.finishedProposals, wildcard) && reads(r.dao.deleted, wildcard) && reads(r.dao.treasuryFrozen, wildcard) && reads(r.dao.maxActiveProposals, wildcard) && reads(r.dao.proposing, wildcard) && reads(r.dao.executing, wildcard)
// @ ensures  reads(r.dao.id, wildcard) && reads(r.dao.name, wildcard) && reads(r.dao.description, wildcard) && reads(r.dao.purpose, wildcard) && reads(r.dao.addr, wildcard) && reads(r.dao.parent, wildcard) && reads(r.dao.children, wildcard) && reads(r.dao.council, wildcard) && reads(r.dao.genID, wildcard) && reads(r.dao.kinds, wildcard) && reads(r.dao.activeProposals, wildcard) && reads(r.dao.finishedProposals, wildcard) && reads(r.dao.deleted, wildcard) && reads(r.dao.treasuryFrozen, wildcard) && reads(r.dao.maxActiveProposals, wildcard) && reads(r.dao.proposing, wildcard) && reads(r.dao.executing, wildcard)
func (r ReadonlyCommonDAO) HasKind(name string) bool {
	return r.dao.HasKind(name)
}

// KindNames returns the names of the registered proposal kinds, sorted.
// @ requires reads(r.dao.id, wildcard) && reads(r.dao.name, wildcard) && reads(r.dao.description, wildcard) && reads(r.dao.purpose, wildcard) && reads(r.dao.addr, wildcard) && reads(r.dao.parent, wildcard) && reads(r.dao.children, wildcard) && reads(r.dao.council, wildcard) && reads(r.dao.genID, wildcard) && reads(r.dao.kinds, wildcard) && reads(r.dao.activeProposals, wildcard) && reads(r.dao.finishedProposals, wildcard) && reads(r.dao.deleted, wildcard) && reads(r.dao.treasuryFrozen, wildcard) && reads(r.dao.maxActiveProposals, wildcard) && reads(r.dao.proposing, wildcard) && reads(r.dao.executing, wildcard)
// @ ensures  reads(r.dao.id, wildcard) && reads(r.dao.name, wildcard) && reads(r.dao.description, wildcard) && reads(r.dao.purpose, wildcard) && reads(r.dao.addr, wildcard) && reads(r.dao.parent, wildcard) && reads(r.dao.children, wildcard) && reads(r.dao.council, wildcard) && reads(r.dao.genID, wildcard) && reads(r.dao.kinds, wildcard) && reads(r.dao.activeProposals, wildcard) && reads(r.dao.finishedProposals, wildcard) && reads(r.dao.deleted, wildcard) && reads(r.dao.treasuryFrozen, wildcard) && reads(r.dao.maxActiveProposals, wildcard) && reads(r.dao.proposing, wildcard) && reads(r.dao.executing, wildcard)
func (r ReadonlyCommonDAO) KindNames() []string {
	return r.dao.KindNames()
}

// Parent returns a read only view of the parent DAO when there is one.
// @ requires reads(r.dao.parent, wildcard)
// @ ensures  reads(r.dao.parent, wildcard)
// @ ensures  found == (r.dao.parent != nil)
func (r ReadonlyCommonDAO) Parent() (_ ReadonlyCommonDAO, found bool) {
	if r.dao.parent == nil {
		return ReadonlyCommonDAO{}, false
	}
	return r.dao.parent.Readonly(), true
}

// ChildrenCount returns the number of direct children DAOs.
// @ requires reads(r.dao.children, wildcard)
// @ ensures  reads(r.dao.children, wildcard)
func (r ReadonlyCommonDAO) ChildrenCount() int {
	return r.dao.children.Len()
}

// IterateChildren iterates the direct children DAOs.
// The callback can return true to stop iteration.
// @ requires reads(r.dao.children, wildcard)
// @ requires fn is ChildVisitor
// @ ensures  reads(r.dao.children, wildcard)
func (r ReadonlyCommonDAO) IterateChildren(fn func(ReadonlyCommonDAO) bool) (stopped bool) {
	r.dao.children.ForEach(func(_ int, v any) bool {
		stopped = fn(v.(*CommonDAO).Readonly())
		return stopped
	})
	return stopped
}

// GetProposal returns a read only view of a proposal when it exists.
// @ requires reads(r.dao.id, wildcard) && reads(r.dao.name, wildcard) && reads(r.dao.description, wildcard) && reads(r.dao.purpose, wildcard) && reads(r.dao.addr, wildcard) && reads(r.dao.parent, wildcard) && reads(r.dao.children, wildcard) && reads(r.dao.council, wildcard) && reads(r.dao.genID, wildcard) && reads(r.dao.kinds, wildcard) && reads(r.dao.activeProposals, wildcard) && reads(r.dao.finishedProposals, wildcard) && reads(r.dao.deleted, wildcard) && reads(r.dao.treasuryFrozen, wildcard) && reads(r.dao.maxActiveProposals, wildcard) && reads(r.dao.proposing, wildcard) && reads(r.dao.executing, wildcard)
// @ ensures  reads(r.dao.id, wildcard) && reads(r.dao.name, wildcard) && reads(r.dao.description, wildcard) && reads(r.dao.purpose, wildcard) && reads(r.dao.addr, wildcard) && reads(r.dao.parent, wildcard) && reads(r.dao.children, wildcard) && reads(r.dao.council, wildcard) && reads(r.dao.genID, wildcard) && reads(r.dao.kinds, wildcard) && reads(r.dao.activeProposals, wildcard) && reads(r.dao.finishedProposals, wildcard) && reads(r.dao.deleted, wildcard) && reads(r.dao.treasuryFrozen, wildcard) && reads(r.dao.maxActiveProposals, wildcard) && reads(r.dao.proposing, wildcard) && reads(r.dao.executing, wildcard)
func (r ReadonlyCommonDAO) GetProposal(proposalID uint64) (_ ReadonlyProposal, found bool) {
	p := r.dao.GetProposal(proposalID)
	if p == nil {
		return ReadonlyProposal{}, false
	}
	return p.Readonly(), true
}

// ActiveProposalsSize returns the number of active proposals.
// @ requires reads(r.dao.activeProposals, wildcard) && reads(r.dao.activeProposals.storage, wildcard)
// @ ensures  reads(r.dao.activeProposals, wildcard) && reads(r.dao.activeProposals.storage, wildcard)
func (r ReadonlyCommonDAO) ActiveProposalsSize() int {
	return r.dao.activeProposals.Size()
}

// FinishedProposalsSize returns the number of finished proposals.
// @ requires reads(r.dao.finishedProposals, wildcard) && reads(r.dao.finishedProposals.storage, wildcard)
// @ ensures  reads(r.dao.finishedProposals, wildcard) && reads(r.dao.finishedProposals.storage, wildcard)
func (r ReadonlyCommonDAO) FinishedProposalsSize() int {
	return r.dao.finishedProposals.Size()
}

// IterateActiveProposals iterates read only views of the active proposals.
// The callback can return true to stop iteration.
// @ requires reads(r.dao.activeProposals, wildcard) && reads(r.dao.activeProposals.storage, wildcard)
// @ requires fn is ProposalVisitor
// @ ensures  reads(r.dao.activeProposals, wildcard) && reads(r.dao.activeProposals.storage, wildcard)
func (r ReadonlyCommonDAO) IterateActiveProposals(offset, count int, reverse bool, fn func(ReadonlyProposal) bool) bool {
	return r.dao.activeProposals.Iterate(offset, count, reverse, func(p *Proposal) bool {
		return fn(p.Readonly())
	})
}

// IterateFinishedProposals iterates read only views of the finished proposals.
// The callback can return true to stop iteration.
// @ requires reads(r.dao.finishedProposals, wildcard) && reads(r.dao.finishedProposals.storage, wildcard)
// @ requires fn is ProposalVisitor
// @ ensures  reads(r.dao.finishedProposals, wildcard) && reads(r.dao.finishedProposals.storage, wildcard)
func (r ReadonlyCommonDAO) IterateFinishedProposals(offset, count int, reverse bool, fn func(ReadonlyProposal) bool) bool {
	return r.dao.finishedProposals.Iterate(offset, count, reverse, func(p *Proposal) bool {
		return fn(p.Readonly())
	})
}

// ReadonlyProposal is a read only view of a Proposal. Proposal content is
// exposed flattened (Title, Body): the view never exposes the underlying
// ProposalDefinition, whose Executor would otherwise be callable by any
// holder with the hosting realm's authority.
type ReadonlyProposal struct {
	p *Proposal
}

// Readonly returns a read only view of the proposal.
// @ ensures result.p == p
func (p *Proposal) Readonly() ReadonlyProposal {
	return ReadonlyProposal{p}
}

// ID returns the unique proposal identifier.
// @ requires reads(r.p.id, wildcard)
// @ ensures  reads(r.p.id, wildcard) && result == r.p.id
func (r ReadonlyProposal) ID() uint64 {
	return r.p.id
}

// Status returns the current proposal status.
// @ requires reads(r.p.status, wildcard)
// @ ensures  reads(r.p.status, wildcard) && result == r.p.status
func (r ReadonlyProposal) Status() ProposalStatus {
	return r.p.status
}

// StatusReason returns an optional reason that led to the current proposal status.
// @ requires reads(r.p.statusReason, wildcard)
// @ ensures  reads(r.p.statusReason, wildcard) && result == r.p.statusReason
func (r ReadonlyProposal) StatusReason() string {
	return r.p.statusReason
}

// Creator returns the address of the account that created the proposal.
// @ requires reads(r.p.creator, wildcard)
// @ ensures  reads(r.p.creator, wildcard) && result == r.p.creator
func (r ReadonlyProposal) Creator() address {
	return r.p.creator
}

// CreatedAt returns the time that proposal was created.
// @ requires reads(r.p.createdAt, wildcard)
// @ ensures  reads(r.p.createdAt, wildcard) && result == r.p.createdAt
func (r ReadonlyProposal) CreatedAt() time.Time {
	return r.p.createdAt
}

// VotingDeadline returns the deadline after which no more votes are allowed.
// @ requires reads(r.p.votingDeadline, wildcard)
// @ ensures  reads(r.p.votingDeadline, wildcard) && result == r.p.votingDeadline
func (r ReadonlyProposal) VotingDeadline() time.Time {
	return r.p.votingDeadline
}

// Title returns the proposal definition's title.
// @ requires reads(r.p.definition, wildcard)
// @ ensures  reads(r.p.definition, wildcard)
func (r ReadonlyProposal) Title() string {
	return r.p.definition.Title()
}

// Body returns the proposal definition's body.
// @ requires reads(r.p.definition, wildcard)
// @ ensures  reads(r.p.definition, wildcard)
func (r ReadonlyProposal) Body() string {
	return r.p.definition.Body()
}

// VotingRecord returns a read only record with the submitted votes.
// @ requires reads(r.p.record, wildcard) && reads(r.p.record.ReadonlyVotingRecord, wildcard)
// @ ensures  reads(r.p.record, wildcard) && reads(r.p.record.ReadonlyVotingRecord, wildcard)
func (r ReadonlyProposal) VotingRecord() ReadonlyVotingRecord {
	return r.p.record.Readonly()
}

// Electorate returns a read only view of the proposal's electorate.
// @ requires reads(r.p.id, wildcard) && reads(r.p.status, wildcard) && reads(r.p.definition, wildcard) && reads(r.p.creator, wildcard) && reads(r.p.record, wildcard) && reads(r.p.electorate, wildcard) && reads(r.p.statusReason, wildcard) && reads(r.p.votingDeadline, wildcard) && reads(r.p.createdAt, wildcard)
// @ ensures  reads(r.p.id, wildcard) && reads(r.p.status, wildcard) && reads(r.p.definition, wildcard) && reads(r.p.creator, wildcard) && reads(r.p.record, wildcard) && reads(r.p.electorate, wildcard) && reads(r.p.statusReason, wildcard) && reads(r.p.votingDeadline, wildcard) && reads(r.p.createdAt, wildcard)
func (r ReadonlyProposal) Electorate() *addrset.ReadonlySet {
	return r.p.Electorate()
}
