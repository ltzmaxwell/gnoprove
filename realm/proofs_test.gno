package proofs

import (
	"strings"
	"testing"

	"gno.land/p/nt/testutils/v0"
	"gno.land/p/nt/uassert/v0"
	"gno.land/p/nt/urequire/v0"
)

// Realm state is one tree for the whole file, so each test files under its
// own attester and, where it counts rows, its own package path.

// ownableCert is the claim gnoprove actually produced for an excerpt of
// p/nt/ownable/v0, numbers and all. Nothing in the corpus earns PROVED:
// even this one rests on two premises about the error sentinels.
func ownableCert() Cert {
	return Cert{
		PkgPath:  "gno.land/p/nt/ownable/v0",
		Scope:    ScopeExcerpt,
		SrcHash:  "sha256:978cc970deff6930313927658698f6a20a4d63da9d64642742919df32c928bcd",
		Prover:   "gnoprove 0.1 (5f1cff0399b5)",
		Backend:  "ghcr.io/viperproject/gobra@sha256:5e96431b, z3 image default",
		Verdict:  VerdictPartial,
		Summary:  "3 of 3 functions proved on 2 premises assumed; vacuity PASS/PASS; an excerpt of gno.land/p/nt/ownable/v0, not the package",
		Proved:   3,
		Premises: 2,
		Vacuity:  "PASS/PASS",
	}
}

// grc20Cert is the amber row: eight functions proved, and it only means
// anything on top of thirteen contracts nothing checked.
func grc20Cert() Cert {
	return Cert{
		PkgPath:  "gno.land/p/nt/grc20/v0",
		Scope:    ScopeExcerpt,
		SrcHash:  "sha256:0a4dc1c73a1a6a6e5f4e1a1e8a0b8a52d4f2b3c1d0e9f8a7b6c5d4e3f2a1b0c9",
		Prover:   "gnoprove 0.1 (5f1cff0399b5)",
		Backend:  "ghcr.io/viperproject/gobra@sha256:5e96431b, z3 image default",
		Verdict:  VerdictPartial,
		Summary:  "8 of 8 functions proved on 13 premises assumed; vacuity PASS/PASS; an excerpt of gno.land/p/nt/grc20/v0, not the package",
		Proved:   8,
		Premises: 13,
		Vacuity:  "PASS/PASS",
	}
}

func TestAttestAndRead(cur realm, t *testing.T) {
	who := testutils.TestAddress("reader")
	testing.SetRealm(testing.NewUserRealm(who))

	c := ownableCert()
	c.PkgPath = "gno.land/p/test/read"
	key := Attest(cross(cur), c)

	got := Get(who, c.PkgPath, c.SrcHash)
	urequire.True(t, got != nil, "the claim should be readable back")
	uassert.Equal(t, got.Proved, 3)
	uassert.Equal(t, got.Premises, 2)
	uassert.Equal(t, got.Attester().String(), who.String())
	uassert.True(t, got.Height() > 0, "the registry stamps its own height")
	uassert.True(t, strings.Contains(key, who.String()))

	uassert.Equal(t, len(For(c.PkgPath)), 1)
	uassert.Equal(t, len(For("gno.land/r/nobody/nothing")), 0)
	uassert.True(t, Get(who, c.PkgPath, "sha256:other") == nil, "a different source is a different claim")
}

// The badge is the whole product: it has to state the premises and the
// unchecked binding, because a reader who sees neither has been told the
// claim is stronger than it is.
func TestBadgeStatesThePrice(cur realm, t *testing.T) {
	testing.SetRealm(testing.NewUserRealm(testutils.TestAddress("badger")))
	c := grc20Cert()
	c.PkgPath = "gno.land/p/test/badge"
	Attest(cross(cur), c)

	badge := Badge(c.PkgPath)
	uassert.True(t, strings.Contains(badge, "13 premises assumed"), "the premises must survive into the badge")
	uassert.True(t, strings.Contains(badge, "source binding not checked on chain"))
	uassert.True(t, strings.Contains(badge, "PARTIAL"))
	uassert.Equal(t, Badge("gno.land/p/nt/avl/v0"), "no proof claim for gno.land/p/nt/avl/v0")
}

// Two attesters disagreeing is information. The registry shows both rather
// than choosing, because choosing is what it has no grounds to do.
func TestTwoAttestersBothShow(cur realm, t *testing.T) {
	c := ownableCert()
	c.PkgPath = "gno.land/p/test/disputed"

	testing.SetRealm(testing.NewUserRealm(testutils.TestAddress("agrees")))
	Attest(cross(cur), c)

	disagree := c
	disagree.Verdict = VerdictFailed
	disagree.Summary = "the backend did not verify this file"
	disagree.Proved = 0
	testing.SetRealm(testing.NewUserRealm(testutils.TestAddress("disagrees")))
	Attest(cross(cur), disagree)

	urequire.Equal(t, len(For(c.PkgPath)), 2)
	badge := Badge(c.PkgPath)
	uassert.True(t, strings.Contains(badge, "PARTIAL"))
	uassert.True(t, strings.Contains(badge, "NOT PROVED"))
}

func TestRejectsASelfContradictingRecord(cur realm, t *testing.T) {
	testing.SetRealm(testing.NewUserRealm(testutils.TestAddress("contradicts")))

	proved := ownableCert()
	proved.Verdict = VerdictProved // an excerpt can never certify the package
	urequire.AbortsContains(t, cur, "PROVED contradicts", func() {
		Attest(cross(cur), proved)
	})

	withPremises := grc20Cert()
	withPremises.Scope = ScopePackage
	withPremises.Verdict = VerdictProved
	urequire.AbortsContains(t, cur, "PROVED contradicts", func() {
		Attest(cross(cur), withPremises)
	})

	empty := ownableCert()
	empty.Proved = 0
	urequire.AbortsContains(t, cur, "needs a proved function", func() {
		Attest(cross(cur), empty)
	})
}

func TestRejectsARecordThatCannotBeReRun(cur realm, t *testing.T) {
	testing.SetRealm(testing.NewUserRealm(testutils.TestAddress("unrunnable")))

	noBackend := ownableCert()
	noBackend.Backend = ""
	urequire.AbortsContains(t, cur, "cannot be reproduced", func() {
		Attest(cross(cur), noBackend)
	})

	looseHash := ownableCert()
	looseHash.SrcHash = "978cc970deff6930313927658698f6a20a4d63da9d64642742919df32c928bcd"
	urequire.AbortsContains(t, cur, "must name its algorithm", func() {
		Attest(cross(cur), looseHash)
	})

	badScope := ownableCert()
	badScope.Scope = "whatever"
	urequire.AbortsContains(t, cur, "scope must be", func() {
		Attest(cross(cur), badScope)
	})

	badVerdict := ownableCert()
	badVerdict.Verdict = "GREEN"
	urequire.AbortsContains(t, cur, "unknown verdict", func() {
		Attest(cross(cur), badVerdict)
	})
}

func TestRejectsADuplicate(cur realm, t *testing.T) {
	testing.SetRealm(testing.NewUserRealm(testutils.TestAddress("duplicate")))
	c := ownableCert()
	c.PkgPath = "gno.land/p/test/duplicate"
	Attest(cross(cur), c)
	urequire.AbortsContains(t, cur, "already attested", func() {
		Attest(cross(cur), c)
	})
}

func TestRenderSaysWhatItIsNot(cur realm, t *testing.T) {
	testing.SetRealm(testing.NewUserRealm(testutils.TestAddress("renderer")))
	c := grc20Cert()
	c.PkgPath = "gno.land/p/test/render"
	Attest(cross(cur), c)

	listing := Render("")
	uassert.True(t, strings.Contains(listing, "The chain checks none of them"))
	uassert.True(t, strings.Contains(listing, c.PkgPath))
	uassert.True(t, strings.Contains(listing, "PARTIAL"))

	detail := Render(c.PkgPath)
	uassert.True(t, strings.Contains(detail, "13 premises assumed"))
	uassert.True(t, strings.Contains(detail, "excerpt of the package, not the package as deployed"))
	uassert.True(t, strings.Contains(detail, "gnoprove -recheck"))
	uassert.True(t, strings.Contains(Render("gno.land/r/nobody/nothing"), "No claim for"))
}

// A certificate only a realm can hand over is a certificate nobody can
// file, so the flattened entry point records the same thing.
func TestAttestFieldsIsReachableFromAKey(cur realm, t *testing.T) {
	who := testutils.TestAddress("keyholder")
	testing.SetRealm(testing.NewUserRealm(who))
	c := ownableCert()
	c.PkgPath = "gno.land/p/test/fields"

	AttestFields(cross(cur), c.PkgPath, c.Scope, c.SrcHash, c.Prover, c.Backend,
		c.Verdict, c.Summary, c.Vacuity, c.Proved, c.Assumed, c.NotCovered, c.Premises)

	got := Get(who, c.PkgPath, c.SrcHash)
	urequire.True(t, got != nil, "the flattened call should record the same claim")
	uassert.Equal(t, got.Premises, 2)
	uassert.Equal(t, got.Verdict, VerdictPartial)
}
