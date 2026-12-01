package memberstore

// Verbatim from gno.land/r/gov/dao/memberstore/v0 (memberstore.gno, then
// types.gno) but for `// @` lines. Proved: Get hands the member set out only
// to a caller realm in r/gov/dao's allowedDAOs, on the premise that the list
// is non-empty (gov/dao module), and nothing here reassigns it. Caveat: Get
// returns the MembersByTier itself, mutable, so the holder edits it in place.
// Left out: init (tier closures, router), Render and the render helpers, and
// DeleteAll and GetTotalPower (closures over a value receiver).
// @ use "std/realm"
// @ use "gov/dao"
import (
	"errors"
	"gno.land/p/nt/bptree/v0"
	"gno.land/p/nt/svg/v0"
	"gno.land/p/nt/ufmt/v0"
	"gno.land/r/gov/dao"
	"strings"
)

var (
	members MembersByTier
	tiers   TiersByName // private to prevent external modification
)

const (
	T1 = "T1"
	T2 = "T2"
	T3 = "T3"
)

// Get gets the Members store.
//
// rlm is the cur of an in-scope crossing frame, threaded by the caller.
// The IsCurrent() check rejects stale or stashed realm values — a
// malicious realm cannot replay an old cur to claim allowed-DAO
// identity. After the check, rlm.PkgPath() is the authentic immediate
// caller's realm.
// @ ensures allowedDAO(rlm.PkgPath()) && result.BPTree == members.BPTree
func Get(_ int, rlm realm) MembersByTier {
	if !rlm.IsCurrent() {
		panic("memberstore.Get: rlm is not the caller's live cur (stale capture or sibling frame)")
	}
	currealm := rlm.PkgPath()
	// @raw assume !allowedDAOsEmpty() // allowedDAOs is non-empty: the genesis MsgRun sets it, and UpdateImpl never empties it (proxy.gno)
	if !dao.InAllowedDAOs(currealm) {
		panic("this Realm is not allowed to get the Members data: " + currealm)
	}

	return members
}

// GetTier returns a tier by name. This is a read-only accessor.
func GetTier(name string) (Tier, bool) {
	return tiers.GetTier(name)
}

// IterateTiers iterates over all tiers in order. This is a read-only accessor.
// The callback receives the tier name and tier data.
// Return true from the callback to stop iteration.
func IterateTiers(fn func(name string, tier Tier) bool) {
	tiers.Iterate("", "", func(name string, value interface{}) bool {
		tier, ok := value.(Tier)
		if !ok {
			return false
		}
		return fn(name, tier)
	})
}

// setTiers replaces the tiers configuration.
// This is internal and should only be called via governance proposal execution.
func setTiers(newTiers TiersByName) {
	tiers = newTiers
}

// GetTierPower calculates the effective voting power for a tier given the current members.
// This is a safe accessor that uses the internal tiers configuration.
func GetTierPower(tierName string, members MembersByTier) float64 {
	tier, ok := tiers.GetTier(tierName)
	if !ok {
		return 0
	}
	return tier.PowerHandler(members, tiers)
}


type ErrMemberAlreadyExists struct {
	Tier string
}

// @ ensures result == "member already exists on tier " + e.Tier
func (e *ErrMemberAlreadyExists) Error() string {
	return "member already exists on tier " + e.Tier
}

type Member struct {
	InvitationPoints int
}

func NewMember(invitationPoints int) *Member {
	return &Member{InvitationPoints: invitationPoints}
}

// @ ensures m.InvitationPoints == old(m.InvitationPoints) - 1
func (m *Member) RemoveInvitationPoint() {
	if m.InvitationPoints <= 0 {
		panic("not enough invitation points")
	}

	m.InvitationPoints = m.InvitationPoints - 1
}

// MembersByTier contains all `Member`s indexed by their Address.
type MembersByTier struct {
	*bptree.BPTree // tier name -> address -> member
}

func NewMembersByTier() MembersByTier {
	return MembersByTier{BPTree: bptree.NewBPTree32()}
}

func (mbt MembersByTier) SetTier(tier string) error {
	if ok := mbt.Has(tier); ok {
		return errors.New("tier already exist: " + tier)
	}

	mbt.Set(tier, bptree.NewBPTree32())

	return nil
}

// GetTierSize tries to get how many members are on the specified tier. If the tier does not exists, it returns 0.
func (mbt MembersByTier) GetTierSize(tn string) int {
	tv := mbt.Get(tn)
	if tv == nil {
		return 0
	}

	tree, ok := tv.(*bptree.BPTree)
	if !ok {
		return 0
	}

	return tree.Size()
}

// SetMember adds a new member to the specified tier. The tier index is created on the fly if it does not exists.
func (mbt MembersByTier) SetMember(tier string, addr address, member *Member) error {
	_, t := mbt.GetMember(addr)
	if t != "" {
		return &ErrMemberAlreadyExists{Tier: t}
	}

	if ok := mbt.Has(tier); !ok {
		return errors.New("tier does not exist: " + tier)
	}

	ms := mbt.Get(tier)
	// @raw assume typeOf(ms) == 5 // the members tree holds only *bptree.BPTree tiers (SetTier is its one writer)
	mst := ms.(*bptree.BPTree)

	mst.Set(string(addr), member)

	return nil
}

// GetMember iterate over all tiers to try to find a member by its address. The tier ID is also returned if the Member is found.
func (mbt MembersByTier) GetMember(addr address) (m *Member, t string) {
	mbt.Iterate("", "", func(tn string, msv interface{}) bool {
		mst, ok := msv.(*bptree.BPTree)
		if !ok {
			panic("MembersByTier values can only be bptree.BPTree")
		}

		mv := mst.Get(string(addr))
		if mv == nil {
			return false
		}

		mm, ok := mv.(*Member)
		if !ok {
			panic("MembersByTier values can only be *Member")
		}

		m = mm
		t = tn

		return true
	})

	return
}

// RemoveMember removes a member from any tier
func (mbt MembersByTier) RemoveMember(addr address) (t string) {
	mbt.Iterate("", "", func(tn string, msv interface{}) bool {
		mst, ok := msv.(*bptree.BPTree)
		if !ok {
			panic("MembersByTier values can only be bptree.BPTree")
		}

		_, removed := mst.Remove(string(addr))
		if removed {
			t = tn
		}
		return removed
	})

	return
}

type Tier struct {
	// BasePower defines the standard voting power for the members on this tier.
	BasePower float64

	// InvitationPoints defines how many invitation points users on that tier will receive.
	InvitationPoints int

	// MaxSize calculates the max amount of members expected to be on this tier.
	MaxSize func(membersByTier MembersByTier, tiersByName TiersByName) int

	// MinSize calculates the min amount of members expected to be on this tier.
	MinSize func(membersByTier MembersByTier, tiersByName TiersByName) int

	// PowerHandler calculates what is the final power of this tier after taking into account Members by other tiers.
	PowerHandler func(membersByTier MembersByTier, tiersByName TiersByName) float64
}

// TiersByName contains all tier objects indexed by its name.
type TiersByName struct {
	*bptree.BPTree // *bptree.BPTree[string]Tier
}

// GetTier obtains a Tier struct by its name. It returns false if the Tier is not found.
func (tbn TiersByName) GetTier(tn string) (Tier, bool) {
	val := tbn.Get(tn)
	if val == nil {
		return Tier{}, false
	}

	t, ok := val.(Tier)
	if !ok {
		panic("TiersByName must contains only Tier types")
	}

	return t, true
}
