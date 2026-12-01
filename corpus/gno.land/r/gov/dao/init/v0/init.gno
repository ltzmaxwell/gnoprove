package init

// @ use "std/calls"
// @ use "std/address"

import (
	"chain/runtime"
	_ "regexp"
	_ "strings"

	"gno.land/r/gov/dao"
	"gno.land/r/gov/dao/impl/v0"
	"gno.land/r/gov/dao/memberstore/v0"
)

// Init clears the member store and installs the v0 govDAO implementation.
// Dev chains only: any other chain ID panics.
// @ requires runtime.ChainID() == "dev" || runtime.ChainID() == "tendermint_test"
func Init(cur realm) {
	assertIsDevChain()

	// This is needed because state is saved between unit tests,
	// and we want to avoid having real members used on tests
	memberstore.Get(0, cur).DeleteAll()
	dao.UpdateImpl(cross(cur), dao.NewUpdateRequest(impl.NewGovDAO(), []string{"gno.land/r/gov/dao/impl/v0"}))
}

// InitWithUsers clears the store, then seeds each valid addr as a T1 member
// with 3 invitation points, and installs the v0 govDAO implementation.
// @ requires runtime.ChainID() == "dev" || runtime.ChainID() == "tendermint_test"
// @ requires reads(addrs)
// @ requires for each i, a in addrs: a.IsValid()
func InitWithUsers(cur realm, addrs ...address) {
	assertIsDevChain()

	// This is needed because state is saved between unit tests,
	// and we want to avoid having real members used on tests
	memberstore.Get(0, cur).DeleteAll()
	memberstore.Get(0, cur).SetTier(memberstore.T1)
	// @ invariant acc(addrs, 1/2)
	// @raw invariant forall k: Int :: 0 <= k && k < addrs.slice_len ==> acc(aloc(addrs.slice_arr, addrs.slice_off + k).elem_Str, 1/4)
	for _, a := range addrs {
		if !a.IsValid() {
			panic("invalid address: " + a.String())
		}
		memberstore.Get(0, cur).SetMember(memberstore.T1, a, memberstore.NewMember(3))
	}

	dao.UpdateImpl(cross(cur), dao.NewUpdateRequest(impl.NewGovDAO(), []string{"gno.land/r/gov/dao/impl/v0"}))
}

func assertIsDevChain() {
	chainID := runtime.ChainID()
	if chainID != "dev" && chainID != "tendermint_test" {
		panic("unauthorized")
	}
}
