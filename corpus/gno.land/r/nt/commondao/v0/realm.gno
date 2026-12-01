package commondao

// Verbatim from gno.land/r/nt/commondao/v0 (commondao.gno, public.gno) but for
// `// @` lines. Proved, as a realm invariant: the realm's records are its own
// trees, daos holds only package DAOs (the tag getDAO asserts, a raw premise in
// commondao_latch.gno, proved here), and an invite records its inviter as an
// address string. Invite records the caller as the inviter and touches no
// other invite or DAO record. Left out: DAO creation (createDAO, New and
// genesis: commondao.New with a slice of options), Vote, Execute, Withdraw,
// Resign, the listing (SetListed's parameter shadows the listed tree), the
// views and render. NOT stated: that the realm's records agree
// with the package's (the council, proposal IDs): p/nt/commondao has no model
// an oracle can run here (its p/nt/addrset import does not resolve).
// @ use "std/realm"
// @ use "std/address"
// @ use "bptree/map"
// @ use "commondao/council"
// @ invariant owns(BTree(daos)) && owns(BTree(invites)) && owns(BTree(creators))
// @ invariant owns(daos.fanout) && owns(invites.fanout) && owns(creators.fanout)
// @ invariant for each k, x in daos where x != nil: bkeyOf(daos, x) == k
// @ invariant for each k, x in daos where x != nil: reads(x.(*commondao.CommonDAO).id, wildcard) && reads(x.(*commondao.CommonDAO).name, wildcard) && reads(x.(*commondao.CommonDAO).description, wildcard) && reads(x.(*commondao.CommonDAO).purpose, wildcard) && reads(x.(*commondao.CommonDAO).addr, wildcard) && reads(x.(*commondao.CommonDAO).parent, wildcard) && reads(x.(*commondao.CommonDAO).children, wildcard) && reads(x.(*commondao.CommonDAO).council, wildcard) && reads(x.(*commondao.CommonDAO).genID, wildcard) && reads(x.(*commondao.CommonDAO).kinds, wildcard) && reads(x.(*commondao.CommonDAO).activeProposals, wildcard) && reads(x.(*commondao.CommonDAO).finishedProposals, wildcard) && reads(x.(*commondao.CommonDAO).deleted, wildcard) && reads(x.(*commondao.CommonDAO).treasuryFrozen, wildcard) && reads(x.(*commondao.CommonDAO).maxActiveProposals, wildcard) && reads(x.(*commondao.CommonDAO).proposing, wildcard) && reads(x.(*commondao.CommonDAO).executing, wildcard)
// @ invariant for each k, x in daos where x != nil: membersOwner(x.(*commondao.CommonDAO).council) == k
// @ invariant for each k, x in daos where x != nil: reads(ASet(x.(*commondao.CommonDAO).council), wildcard)
// @ invariant for each a, x in invites where x != nil: len(x.(string)) >= 0
/*@
// The DAO a council member set belongs to: distinct DAOs the realm holds never
// share one (each New makes its own set).
pure func membersOwner(s *addrset.Set) string
@*/
import (
	_ "gno.land/p/nt/addrset/v0"
	"chain"
	"strconv"
	"gno.land/p/moul/txlink/v0"
	"gno.land/p/nt/bptree/v0"
	"gno.land/p/nt/commondao/v0"
	"gno.land/p/nt/seqid/v0"
	// unsafe is used only for the CurrentRealm call in assertRunningPath when
	// checking the deployment path. Caller authentication uses cur.Previous().
	"chain/runtime/unsafe"
	"strings"
)



// pkgPath is this realm's package path, fixed regardless of quarantine
// location. DAO treasury addresses derive from it, so they are stable
// across a SAME-PATH redeploy. Moving to a different package path (e.g.
// .../v1) changes cur.Sub derivation and would strand existing treasuries
// unless a drain executor ran first (see gnovm/adr/pr5890_realm_sub.md
// §Cross-host identity); this realm ships no such migration executor.
const pkgPath = "gno.land/r/nt/commondao/v0"

// CommonDAOID is the ID of the realm's DAO.
const CommonDAOID uint64 = 1

var (
	daoID     seqid.ID
	realmLink = txlink.Realm(pkgPath)
	daos      = bptree.NewBPTree32() // string(ID) -> *commondao.CommonDAO
	invites   = bptree.NewBPTree32() // string(address) -> address(inviter)
	creators  = bptree.NewBPTree32() // string(address) -> struct{}; consumed-invite marker
	listed    = bptree.NewBPTree32() // string(ID) -> uint64(ID); home-index opt-in
)

// @ requires owns(BTree(daos)) && owns(daos.fanout)
// @ ensures  owns(BTree(daos)) && owns(daos.fanout)
// @ requires for each k, x in daos where x != nil: x.(*commondao.CommonDAO) != nil
// @ ensures result != nil ==> bstored(daos, bkeyOf(daos, result)) == result
// @ requires for each k, x in daos where x != nil: bkeyOf(daos, x) == k
// @ ensures for each k, x in daos: x == old(x)
// @ ensures forall v any :: {bkeyOf(daos, v)} bkeyOf(daos, v) == old(bkeyOf(daos, v))
func getDAO(daoID uint64) *commondao.CommonDAO {
	key := makeIDKey(daoID)
	if v := daos.Get(key); v != nil {
		return v.(*commondao.CommonDAO)
	}
	return nil
}

// @ requires owns(BTree(daos)) && owns(daos.fanout)
// @ ensures  owns(BTree(daos)) && owns(daos.fanout)
// @ requires for each k, x in daos where x != nil: x.(*commondao.CommonDAO) != nil
// @ ensures result != nil && bstored(daos, bkeyOf(daos, result)) == result
// @ requires for each k, x in daos where x != nil: bkeyOf(daos, x) == k
// @ ensures for each k, x in daos: x == old(x)
// @ ensures forall v any :: {bkeyOf(daos, v)} bkeyOf(daos, v) == old(bkeyOf(daos, v))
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

// isCreator reports whether an address has already consumed an invite and
// may create further DAOs without another one.
// @ requires owns(BTree(creators)) && owns(creators.fanout)
// @ ensures  owns(BTree(creators)) && owns(creators.fanout) && result == (bstored(creators, addr.String()) != nil)
func isCreator(addr address) bool {
	return creators.Has(addr.String())
}



// subpathOf returns the realm sub-identity subpath that acts for a DAO.
func subpathOf(daoID uint64) string {
	return "dao/" + strconv.FormatUint(daoID, 10)
}

// daoAddress derives a DAO's treasury address: the address of the realm
// sub-identity cur.Sub(subpathOf(daoID)) that executors mint to move its
// funds. Pure derivation; DAO IDs are never reused, so the address is
// collision free and stable.
func daoAddress(daoID uint64) address {
	return chain.DerivePkgSubAddr(pkgPath, subpathOf(daoID))
}






// assertCurrent guards every public crossing entry. Authentication reads
// cur.Previous() and Execute mints cur.Sub(...) for the executor; both
// require cur to be the live top-of-frame realm (AGENTS.md / interrealm-v2).
// Every entry is only reachable via a cross today, so this is
// defense-in-depth against a future non-crossing caller.
func assertCurrent(cur realm) {
	if !cur.IsCurrent() {
		panic("commondao: cur realm is not current")
	}
}



// Invite invites a user to the realm.
// A user invitation is required to start creating new DAOs.
// @ ensures for each k, x in daos: x == old(x)
// @ ensures bstored(invites, invitee.String()) == any(callerOf(cur).String())
// @ ensures exists k string :: {bstored(daos, k)} bstored(daos, k) != nil && amember(bstored(daos, k).(*commondao.CommonDAO).council, callerOf(cur))
// @ ensures for each a, x in invites where a != invitee.String(): x == old(x)
func Invite(cur realm, invitee address) {
	assertCurrent(cur)

	if !invitee.IsValid() {
		panic("invalid address")
	}

	dao := mustGetDAO(CommonDAOID)
	caller := cur.Previous().Address()
	if !dao.Council().Has(caller) {
		panic("unauthorized")
	}

	invites.Set(invitee.String(), caller.String())
}

// IsInvited checks if an address has an invitation to the realm.
// @ ensures result == (bstored(invites, addr.String()) != nil)
func IsInvited(addr address) bool {
	return isInvited(addr)
}









// Funded is the optional contract a proposal definition implements when its
// executor moves funds from a DAO other than the proposal's host: it names,
// by ID, the DAO whose sub-identity address funds the executor. Execute
// resolves that DAO, mints its terminal RealmSend-only sub and passes it to
// the ExecFunc; a definition that does not implement Funded receives the
// host DAO's own sub by default. The returned ID must identify the DAO the
// definition validates its fund movement against (e.g. the DAO being spent,
// swept or dissolved).
//
// It lives realm-side, not in /p/: minting a DAO sub needs the host realm's
// cur (cur.Sub), so only the host — never the package — can honor it. /p/
// dispatches CapExempt/Executable/Validable itself, but Execute (the host)
// is the sole consumer of Funded, so the package has no reason to know it.
type Funded interface {
	// FundingDAOID returns the ID of the DAO whose sub-address funds the
	// executor.
	FundingDAOID() uint64
}




// @ requires owns(BTree(invites)) && owns(invites.fanout)
// @ ensures  owns(BTree(invites)) && owns(invites.fanout) && result == (bstored(invites, addr.String()) != nil)
// @ ensures  for each a, x in invites: x == old(x)
func isInvited(addr address) bool {
	return invites.Has(addr.String())
}

// @ requires owns(BTree(invites)) && owns(invites.fanout)
// @ ensures  owns(BTree(invites)) && owns(invites.fanout)
// @ ensures  for each a, x in invites: x == old(x)
func assertIsInvited(addr address) {
	if !isInvited(addr) {
		panic("unauthorized")
	}
}

func assertDAONameIsValid(name string) {
	if name == "" {
		panic("DAO name is empty")
	}

	if len(name) > 60 {
		panic("DAO name is too long, max length is 60 characters")
	}
}

func assertDAOPurposeIsValid(purpose string) {
	if purpose == "" {
		panic("DAO purpose is empty")
	}

	if len(purpose) > 250 {
		panic("DAO purpose is too long, max length is 250 characters")
	}
}

func assertDAODescriptionIsValid(description string) {
	if len(description) > 250 {
		panic("DAO description is too long, max length is 250 characters")
	}
}

// @ requires dao != nil && reads(dao.id, wildcard) && reads(dao.name, wildcard) && reads(dao.description, wildcard) && reads(dao.purpose, wildcard) && reads(dao.addr, wildcard) && reads(dao.parent, wildcard) && reads(dao.children, wildcard) && reads(dao.council, wildcard) && reads(dao.genID, wildcard) && reads(dao.kinds, wildcard) && reads(dao.activeProposals, wildcard) && reads(dao.finishedProposals, wildcard) && reads(dao.deleted, wildcard) && reads(dao.treasuryFrozen, wildcard) && reads(dao.maxActiveProposals, wildcard) && reads(dao.proposing, wildcard) && reads(dao.executing, wildcard) && reads(ASet(dao.council), wildcard)
// @ ensures  reads(dao.council, wildcard) && reads(ASet(dao.council), wildcard) && amember(dao.council, caller)
func assertCallerIsCouncilMember(caller address, dao *commondao.CommonDAO) {
	if !dao.Council().Has(caller) {
		panic("caller is not a council member")
	}
}

