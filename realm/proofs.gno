// Package proofs is a registry of proof certificates for Gno packages.
//
// What it is: a signed claims board. An attester records what a prover run
// established about a package's source, together with everything that run
// did NOT cover, and anyone with the certificate can re-run it and falsify
// the claim off-chain.
//
// What it is not: an on-chain proof checker. Two facts make that
// impossible today, and both are stated in every badge this realm renders
// rather than left for a reader to discover:
//
//   - A realm cannot read another package's source, so the registry cannot
//     check SrcHash against the package the claim names. The binding holds
//     only as far as someone checks it through the vm/qfile query.
//   - A solver cannot run in the VM, so the proof itself is never replayed
//     here.
//
// Claims are keyed by their attester, so an attester can only ever spam
// their own name, and the realm never picks a winner between two claims
// about the same package.
package proofs

import (
	"chain"
	"chain/runtime"
	"strings"

	"gno.land/p/nt/avl/v0"
	"gno.land/p/nt/ufmt/v0"
)

// Cert is one prover run, as recorded on chain. Every field after Summary
// is the price of the claim; a registry that stored only the verdict would
// be a sticker rather than evidence.
type Cert struct {
	PkgPath    string // the package the source belongs to
	Scope      string // ScopePackage or ScopeExcerpt
	SrcHash    string // canonical hash of the source that was proved
	Prover     string // name, version and revision
	Backend    string // solver image and Z3, without which it cannot be re-run
	Verdict    string // one of the verdicts below
	Summary    string // the weakest link, in one line
	Proved     int
	Assumed    int // contracts taken on trust: not checked
	NotCovered int // functions the prover could not translate
	Premises   int // imported contracts the author asserted
	Vacuity    string

	attester address
	height   int64
}

// Scopes. An excerpt is byte-identical to lines of the package it names
// and is still not that package, so it can never certify a deployed one.
const (
	ScopePackage = "package"
	ScopeExcerpt = "excerpt"
)

// Verdicts, as gnoprove computes them. The registry re-derives none of
// them; it checks that the verdict it was handed is one of these and that
// the counts do not contradict it.
const (
	VerdictProved       = "PROVED"
	VerdictPartial      = "PARTIAL"
	VerdictNothing      = "NOTHING-PROVED"
	VerdictVacuous      = "VACUOUS"
	VerdictInconclusive = "INCONCLUSIVE"
	VerdictFailed       = "FAILED"
)

const attestEvent = "ProofAttested"

// certs is keyed attester \x00 pkgPath \x00 srcHash, so a prefix scan finds
// one attester's claims and a full scan finds every claim about a package.
var certs = avl.NewTree()

// Attest records a claim under the caller's own address. It cannot check
// the claim: what backs it is that the certificate names the prover
// revision, the solver image and the source hash, so anyone can re-run it.
//
// This shape is reachable from another realm. A signing user calls
// AttestFields, because MsgCall builds only primitive arguments.
func Attest(cur realm, c Cert) string {
	return attest(cur.Previous().Address(), c)
}

// AttestFields is the same record, flattened. MsgCall cannot build a
// struct argument, so a certificate reaches the chain as its fields or it
// does not reach it at all; `gnoprove -callargs` emits them in this order.
func AttestFields(
	cur realm,
	pkgPath, scope, srcHash, prover, backend, verdict, summary, vacuity string,
	proved, assumed, notCovered, premises int,
) string {
	return attest(cur.Previous().Address(), Cert{
		PkgPath:    pkgPath,
		Scope:      scope,
		SrcHash:    srcHash,
		Prover:     prover,
		Backend:    backend,
		Verdict:    verdict,
		Summary:    summary,
		Vacuity:    vacuity,
		Proved:     proved,
		Assumed:    assumed,
		NotCovered: notCovered,
		Premises:   premises,
	})
}

func attest(caller address, c Cert) string {
	validate(&c)
	c.attester = caller
	c.height = runtime.ChainHeight()

	key := certKey(caller, c.PkgPath, c.SrcHash)
	if certs.Has(key) {
		panic("proofs: already attested by this address for this source")
	}
	certs.Set(key, &c)
	chain.Emit(
		attestEvent,
		"pkgpath", c.PkgPath,
		"srchash", c.SrcHash,
		"verdict", c.Verdict,
		"attester", caller.String(),
	)
	return key
}

// validate rejects a certificate that contradicts itself. It is not a
// check of the proof -- nothing here can check that -- only of the record:
// a PROVED verdict carrying assumed contracts would misrepresent a run the
// prover itself called PARTIAL.
func validate(c *Cert) {
	switch {
	case c.PkgPath == "":
		panic("proofs: no package path")
	case c.SrcHash == "":
		panic("proofs: no source hash")
	case !strings.HasPrefix(c.SrcHash, "sha256:"):
		panic("proofs: source hash must name its algorithm")
	case c.Prover == "":
		panic("proofs: no prover")
	case c.Backend == "":
		panic("proofs: no backend, so the run cannot be reproduced")
	case c.Scope != ScopePackage && c.Scope != ScopeExcerpt:
		panic("proofs: scope must be " + ScopePackage + " or " + ScopeExcerpt)
	case c.Proved < 0 || c.Assumed < 0 || c.NotCovered < 0 || c.Premises < 0:
		panic("proofs: negative count")
	}
	if !knownVerdict(c.Verdict) {
		panic("proofs: unknown verdict " + c.Verdict)
	}
	if c.Verdict == VerdictProved && (c.Assumed > 0 || c.NotCovered > 0 || c.Premises > 0 || c.Scope == ScopeExcerpt) {
		panic("proofs: PROVED contradicts what this certificate says was not covered")
	}
	if c.Verdict != VerdictNothing && c.Verdict != VerdictFailed && c.Proved == 0 {
		panic("proofs: a verdict above NOTHING-PROVED needs a proved function")
	}
}

func knownVerdict(v string) bool {
	switch v {
	case VerdictProved, VerdictPartial, VerdictNothing,
		VerdictVacuous, VerdictInconclusive, VerdictFailed:
		return true
	}
	return false
}

// Get returns one claim, or nil.
func Get(attester address, pkgPath, srcHash string) *Cert {
	v := certs.Get(certKey(attester, pkgPath, srcHash))
	if v == nil {
		return nil
	}
	return v.(*Cert)
}

// For returns every claim about a package, from every attester. The realm
// does not rank them: two attesters disagreeing is information, and
// picking one would throw it away.
func For(pkgPath string) []*Cert {
	var out []*Cert
	certs.Iterate("", "", func(_ string, v any) bool {
		if c := v.(*Cert); c.PkgPath == pkgPath {
			out = append(out, c)
		}
		return false
	})
	return out
}

// Count is how many claims the registry holds.
func Count() int { return certs.Size() }

// Badge is the line another realm puts in its own Render. It states the
// weakest link, never the headline, and it always says that the chain did
// not check the binding to the package.
//
//	func Render(path string) string {
//	    return proofs.Badge("gno.land/p/nt/ownable/v0") + "\n" + body()
//	}
func Badge(pkgPath string) string {
	found := For(pkgPath)
	if len(found) == 0 {
		return "no proof claim for " + pkgPath
	}
	lines := make([]string, 0, len(found))
	for _, c := range found {
		lines = append(lines, c.Line())
	}
	return strings.Join(lines, "\n")
}

// Line is one claim as a reader should see it: the mark comes from the
// verdict, the text from the prover's own summary, and the caveat is
// unconditional because the chain never checked the binding.
func (c *Cert) Line() string {
	return ufmt.Sprintf("%s %s - %s (%s, claimed by %s; source binding not checked on chain)",
		mark(c.Verdict), c.PkgPath, c.Summary, c.Prover, c.attester.String())
}

func mark(verdict string) string {
	switch verdict {
	case VerdictProved:
		return "OK"
	case VerdictPartial:
		return "PARTIAL"
	case VerdictInconclusive:
		return "UNKNOWN"
	}
	return "NOT PROVED"
}

// Attester and Height are what the registry itself knows about a claim, as
// against what the attester told it.
func (c *Cert) Attester() address { return c.attester }
func (c *Cert) Height() int64     { return c.height }

func certKey(attester address, pkgPath, srcHash string) string {
	return attester.String() + "\x00" + pkgPath + "\x00" + srcHash
}
