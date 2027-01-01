package frame

import "testing"

// checkClauses restates, as running Gno, every clause
// `speclib/std/realm.spec` assumes about a realm. A failure here means
// the model and the machine disagree.
func checkClauses(t *testing.T, where string, r realm) {
	// assume pure func (r realm) IsCode() bool
	//   ensures result == (r.PkgPath() != "")
	if r.IsCode() != (r.PkgPath() != "") {
		t.Errorf("%s: IsCode()=%t but PkgPath()=%q", where, r.IsCode(), r.PkgPath())
	}
	// assume pure func (r realm) IsUserCall() bool
	//   ensures result == (r.PkgPath() == "")
	if r.IsUserCall() != (r.PkgPath() == "") {
		t.Errorf("%s: IsUserCall()=%t but PkgPath()=%q", where, r.IsUserCall(), r.PkgPath())
	}
	// assume pure func (r realm) IsUser() bool
	//   ensures result == (r.IsUserCall() || r.IsUserRun())
	if r.IsUser() != (r.IsUserCall() || r.IsUserRun()) {
		t.Errorf("%s: IsUser()=%t but IsUserCall()=%t IsUserRun()=%t",
			where, r.IsUser(), r.IsUserCall(), r.IsUserRun())
	}
	// `pure` itself: the same read twice gives the same answer. This is
	// the whole of what the READS line claims, so it is the whole of
	// what has to hold.
	// assume pure func (r realm) Address() address
	if r.Address() != r.Address() {
		t.Errorf("%s: Address() is not a function of the frame", where)
	}
	// assume pure func (r realm) PkgPath() string
	if r.PkgPath() != r.PkgPath() {
		t.Errorf("%s: PkgPath() is not a function of the frame", where)
	}
	// assume pure func (r realm) IsUserRun() bool
	if r.IsUserRun() != r.IsUserRun() {
		t.Errorf("%s: IsUserRun() is not a function of the frame", where)
	}
	// assume pure func (r realm) IsEphemeral() bool
	if r.IsEphemeral() != r.IsEphemeral() {
		t.Errorf("%s: IsEphemeral() is not a function of the frame", where)
	}
	// assume pure func (r realm) Subpath() string
	if r.Subpath() != r.Subpath() {
		t.Errorf("%s: Subpath() is not a function of the frame", where)
	}
}

func TestClausesHoldOnTheMachine(cur realm, t *testing.T) {
	checkClauses(t, "the test's own frame", cur)

	// One crossing deeper, which is the shape every realm entry point has.
	func(cur realm) {
		checkClauses(t, "one crossing in", cur)

		// And its caller, reached the way ownable reaches it.
		checkClauses(t, "the caller", cur.Previous())
	}(cross(cur))
}

// TestPreviousIsStable is the clause that lets a contract name the
// caller: within one frame, Previous() does not move.
func TestPreviousIsStable(cur realm, t *testing.T) {
	func(cur realm) {
		// assume pure func (r realm) Previous() realm
		if a, b := cur.Previous().Address(), cur.Previous().Address(); a != b {
			t.Errorf("Previous().Address() moved under one frame: %q then %q", a, b)
		}
	}(cross(cur))
}

// TestPreviousIsACopy: cross(r) hands the callee a copy of r's fields, which
// is not r and is never current, whose own previous is r's.
func TestPreviousIsACopy(cur realm, t *testing.T) {
	func(cur realm) {
		prev := func(cur realm) realm { return cur.Previous() }
		p := prev(cross(cur))
		if p == cur || p.IsCurrent() || p == prev(cross(cur)) {
			t.Error("a callee's previous realm is its caller's own value")
		}
		if p.Address() != cur.Address() || p.PkgPath() != cur.PkgPath() ||
			p.IsUserRun() != cur.IsUserRun() || p.Previous() != cur.Previous() {
			t.Error("a callee's previous realm differs from its caller in a field")
		}
	}(cross(cur))
}

// TestTwoFramesOfOneRealmAreNotBothCurrent is why IsCurrent is NOT in
// the library. A re-entry A->B->A puts two frames of one realm on the
// stack; they have the same address and the same pkgPath, so a model
// that made IsCurrent pure in those would call both of them current. A
// reentrancy guard written on IsCurrent would then be proved safe when
// it is not. This records that the machine really does distinguish them.
func TestTwoFramesOfOneRealmAreNotBothCurrent(cur realm, t *testing.T) {
	func(cur realm) {
		outer := cur
		if !outer.IsCurrent() {
			t.Fatal("the frame we are in is not current")
		}
		func(cur realm) {
			inner := cur
			if !inner.IsCurrent() {
				t.Error("the inner frame is not current")
			}
			if outer.Address() != inner.Address() || outer.PkgPath() != inner.PkgPath() {
				t.Fatal("the two frames are not the same realm, so this proves nothing")
			}
			if outer.IsCurrent() {
				t.Error("BOTH frames of one realm report current: " +
					"IsCurrent is not pure in (addr, pkgPath), and a model " +
					"that assumed it were would prove a false reentrancy guard")
			}
		}(cross(outer))
	}(cross(cur))
}
