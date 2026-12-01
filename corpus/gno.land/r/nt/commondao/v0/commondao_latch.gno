// Verbatim from gno.land/r/nt/commondao/v0: the realm's global
// re-entrancy latch, Execute that raises it around the proposal
// executor, and Vote, which the realm leaves unlatched on purpose.
// @ noreentry executing
package commondao

import (
	"gno.land/p/nt/bptree/v0"
	"gno.land/p/nt/commondao/v0"
	"gno.land/p/nt/seqid/v0"
	"strconv"
)

var (
	daos      = bptree.NewBPTree32() // string(ID) -> *commondao.CommonDAO
)

// reentrancy.gno:47-62.
var executing bool

// Panics if raised, so it returns only having raised it.
// @ ensures executing
func enterExecute() {
	if executing {
		panic("commondao: re-entrant Execute is not allowed")
	}
	executing = true
}

// @ ensures !executing
func leaveExecute() {
	executing = false
}

func getDAO(daoID uint64) *commondao.CommonDAO {
	key := makeIDKey(daoID)
	if v := daos.Get(key); v != nil {
		// commondao.gno:27; nothing models the tree, so this is a premise.
		// @raw assume typeOf(v) == 1 // the tree holds only DAOs
		return v.(*commondao.CommonDAO)
	}
	return nil
}

func mustGetDAO(daoID uint64) *commondao.CommonDAO {
	dao := getDAO(daoID)
	if dao == nil {
		panic("DAO not found")
	}
	return dao
}

func makeIDKey(daoID uint64) string {
	return seqid.ID(daoID).String()
}

func subpathOf(daoID uint64) string {
	return "dao/" + strconv.FormatUint(daoID, 10)
}

func assertCurrent(cur realm) {
	if !cur.IsCurrent() {
		panic("commondao: cur realm is not current")
	}
}

// Unlatched on purpose: an executor acting as its DAO elsewhere votes.
func Vote(cur realm, daoID, proposalID uint64, vote commondao.VoteChoice, reason string) {
	assertCurrent(cur)

	dao := mustGetDAO(daoID)
	caller := cur.Previous().Address()
	err := dao.Vote(caller, proposalID, vote, reason)
	if err != nil {
		panic(err)
	}
}

type Funded interface {
	FundingDAOID() uint64
}

// The latch is clear on entry and clear again on the way out; while the
// executor runs it is set, so nothing re-enters Execute.
// @ requires !executing
// @ ensures !executing
func Execute(cur realm, daoID, proposalID uint64) {
	assertCurrent(cur)

	enterExecute()
	defer leaveExecute()

	dao := mustGetDAO(daoID)
	// @raw inhale acc(dao.gno__X2Eland__p__nt__commondao__v0_CommonDAO_id, wildcard) && acc(dao.gno__X2Eland__p__nt__commondao__v0_CommonDAO_name, wildcard) && acc(dao.gno__X2Eland__p__nt__commondao__v0_CommonDAO_description, wildcard) && acc(dao.gno__X2Eland__p__nt__commondao__v0_CommonDAO_purpose, wildcard) && acc(dao.gno__X2Eland__p__nt__commondao__v0_CommonDAO_addr, wildcard) && acc(dao.gno__X2Eland__p__nt__commondao__v0_CommonDAO_parent, wildcard) && acc(dao.gno__X2Eland__p__nt__commondao__v0_CommonDAO_children, wildcard) && acc(dao.gno__X2Eland__p__nt__commondao__v0_CommonDAO_council, wildcard) && acc(dao.gno__X2Eland__p__nt__commondao__v0_CommonDAO_genID, wildcard) && acc(dao.gno__X2Eland__p__nt__commondao__v0_CommonDAO_kinds, wildcard) && acc(dao.gno__X2Eland__p__nt__commondao__v0_CommonDAO_activeProposals, wildcard) && acc(dao.gno__X2Eland__p__nt__commondao__v0_CommonDAO_finishedProposals, wildcard) && acc(dao.gno__X2Eland__p__nt__commondao__v0_CommonDAO_deleted, wildcard) && acc(dao.gno__X2Eland__p__nt__commondao__v0_CommonDAO_treasuryFrozen, wildcard) && acc(dao.gno__X2Eland__p__nt__commondao__v0_CommonDAO_maxActiveProposals, wildcard) && acc(dao.gno__X2Eland__p__nt__commondao__v0_CommonDAO_proposing, wildcard) && acc(dao.gno__X2Eland__p__nt__commondao__v0_CommonDAO_executing, wildcard) // the DAO read out of the tree is readable
	p := dao.GetProposal(proposalID)
	if p == nil {
		panic(commondao.ErrProposalNotFound)
	}

	// The executor's funding hook: a call through an interface, which may
	// call back into this realm.
	op := daoID
	// @raw inhale acc(p.gno__X2Eland__p__nt__commondao__v0_Proposal_id, wildcard) && acc(p.gno__X2Eland__p__nt__commondao__v0_Proposal_status, wildcard) && acc(p.gno__X2Eland__p__nt__commondao__v0_Proposal_definition, wildcard) && acc(p.gno__X2Eland__p__nt__commondao__v0_Proposal_creator, wildcard) && acc(p.gno__X2Eland__p__nt__commondao__v0_Proposal_record, wildcard) && acc(p.gno__X2Eland__p__nt__commondao__v0_Proposal_electorate, wildcard) && acc(p.gno__X2Eland__p__nt__commondao__v0_Proposal_statusReason, wildcard) && acc(p.gno__X2Eland__p__nt__commondao__v0_Proposal_votingDeadline, wildcard) && acc(p.gno__X2Eland__p__nt__commondao__v0_Proposal_createdAt, wildcard) // the proposal the DAO returns is readable
	if f, ok := p.Definition().(Funded); ok {
		op = f.FundingDAOID()
	}
	sub := cur.Sub(subpathOf(op))

	err := dao.Execute(proposalID, sub)
	// @ assert executing
	if err != nil {
		panic(err)
	}
}
