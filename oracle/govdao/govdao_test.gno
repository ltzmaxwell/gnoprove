package govdao

import (
	"testing"

	"gno.land/r/gov/dao"
)

// Paths asked about: a user realm's "", listed ones, and strangers.
var paths = []string{"", "gno.land/r/a", "gno.land/r/b", "gno.land/r/c", "gno.land/r/a/sub", " gno.land/r/a"}

// allowedDAOsEmpty() and allowedDAO(pkg) of speclib/gov/dao.spec.
func allowedDAOsEmpty() bool { return len(dao.AllowedDAOs()) == 0 }

func allowedDAO(pkg string) bool {
	for _, d := range dao.AllowedDAOs() {
		if d == pkg {
			return true
		}
	}
	return false
}

func check(t *testing.T, state string) {
	for _, p := range paths {
		// assume func dao.InAllowedDAOs(pkg string) bool
		//   ensures result ==> (allowedDAOsEmpty() || allowedDAO(pkg))
		if got := dao.InAllowedDAOs(p); got != (allowedDAOsEmpty() || allowedDAO(p)) {
			t.Errorf("%s: InAllowedDAOs(%q) = %v, list %v", state, p, got, dao.AllowedDAOs())
		}
	}
}

// Empty first (every caller admitted), then set by UpdateImpl, which the
// empty list lets any caller run; both states must be reached.
func TestInAllowedDAOs(cur realm, t *testing.T) {
	if !allowedDAOsEmpty() {
		t.Fatal("the list starts set; the empty state is not sampled")
	}
	check(t, "empty")
	dao.UpdateImpl(cross(cur), dao.NewUpdateRequest(nil, []string{"gno.land/r/a", "gno.land/r/b"}))
	if allowedDAOsEmpty() {
		t.Fatal("UpdateImpl did not set the list")
	}
	check(t, "set")
}

func TestProposalBuilderClauses(cur realm, t *testing.T) {
	cb := func(cur realm) error { return nil }
	// assume func dao.NewSimpleExecutor(a0 int, rlm realm, callback func(realm) error, description string) *dao.SimpleExecutor
	//   ensures result != nil
	if ex := dao.NewSimpleExecutor(0, cur, cb, "oracle test"); ex == nil {
		t.Fatal("NewSimpleExecutor returned nil")
	}
}
