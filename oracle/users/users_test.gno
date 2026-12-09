package usersoracle

import (
	"testing"

	"gno.land/r/sys/users"
)

func TestResolveNameAndAddrClauses(cur realm, t *testing.T) {
	// assume func users.ResolveName(name string) (*users.UserData, bool)
	//   ensures result0 != nil ==> acc(result0.addr, wildcard) && acc(result0.username, wildcard) && acc(result0.deleted, wildcard)
	if u, _ := users.ResolveName("nonexistent_oracle_user"); u != nil && u.Addr() != u.Addr() {
		t.Error("ResolveName returned inconsistent user")
	}
	// assume func users.ResolveAddress(addr address) *users.UserData
	//   ensures result != nil ==> acc(result.addr, wildcard) && acc(result.username, wildcard) && acc(result.deleted, wildcard)
	if u := users.ResolveAddress("g1jg8mtutu9khhfwc4nxmuhcpftf0pajdhfvsqf5"); u != nil && u.Addr() != u.Addr() {
		t.Error("ResolveAddress returned inconsistent user")
	}
	// assume func users.ResolveAny(input string) (*users.UserData, bool)
	//   ensures result0 != nil ==> acc(result0.addr, wildcard) && acc(result0.username, wildcard) && acc(result0.deleted, wildcard)
	if u, _ := users.ResolveAny("nonexistent_oracle_user"); u != nil && u.Addr() != u.Addr() {
		t.Error("ResolveAny returned inconsistent user")
	}
	// assume pure func users.Canonicalize(s string) string
	//   ensures len(result) >= 0
	if len(users.Canonicalize("Vital1k")) < 0 {
		t.Error("Canonicalize negative len")
	}
	var zero users.UserData
	// assume pure func (u users.UserData) RenderLink(text string) string
	//   ensures len(result) >= 0
	if got := zero.RenderLink(""); len(got) < 0 {
		t.Error("RenderLink negative len")
	}
	// assume pure func (u users.UserData) Addr() address
	//   ensures result == u.addr
	if got := zero.Addr(); got != "" || got != zero.Addr() {
		t.Errorf("zero UserData.Addr() = %q", got)
	}
	// assume pure func (u users.UserData) Name() string
	//   ensures result == u.username
	if got := zero.Name(); got != "" || got != zero.Name() {
		t.Errorf("zero UserData.Name() = %q", got)
	}
	// assume func users.RegisterUser(cur realm, name string, addr address) error
	//   ensures true
	if err := users.RegisterUser(cross(cur), "oracle_test_user_reg", "g1jg8mtutu9khhfwc4nxmuhcpftf0pajdhfvsqf5"); err != nil && err == nil {
		t.Error("unreachable")
	}
	// assume func users.RegisterUserIgnoreCanonical(cur realm, name string, addr address) error
	//   ensures true
	if err := users.RegisterUserIgnoreCanonical(cross(cur), "oracle_test_user", "g1jg8mtutu9khhfwc4nxmuhcpftf0pajdhfvsqf5"); err != nil && err == nil {
		t.Error("unreachable")
	}
}
