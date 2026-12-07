package usersoracle

import (
	"testing"

	"gno.land/r/sys/users"
)

func TestResolveNameAndAddrClauses(t *testing.T) {
	// assume func users.ResolveName(name string) (*users.UserData, bool)
	//   ensures result0 != nil ==> acc(result0.addr, wildcard) && acc(result0.username, wildcard) && acc(result0.deleted, wildcard)
	if u, _ := users.ResolveName("nonexistent_oracle_user"); u != nil && u.Addr() != u.Addr() {
		t.Error("ResolveName returned inconsistent user")
	}
	var zero users.UserData
	// assume pure func (u users.UserData) Addr() address
	//   ensures result == u.addr
	if got := zero.Addr(); got != "" || got != zero.Addr() {
		t.Errorf("zero UserData.Addr() = %q", got)
	}
}
