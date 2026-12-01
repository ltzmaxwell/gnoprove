package proofs

import (
	"strings"

	"gno.land/p/nt/ufmt/v0"
)

// Render lists every claim, or one package's claims under :<pkgpath>.
//
// The header is not decoration. A reader who takes a row here for a proof
// that the chain checked has misread the registry, and the only place to
// say so is where the rows are.
func Render(path string) string {
	var b strings.Builder
	b.WriteString("# Proof certificates\n\n")
	b.WriteString("Claims that a prover run established something about a package's source.\n")
	b.WriteString("The chain checks none of them: it cannot read another package's source,\n")
	b.WriteString("and it cannot run a solver. Each row names the prover revision, the\n")
	b.WriteString("solver and the source hash, which is what lets anyone re-run it and say\n")
	b.WriteString("the row is wrong.\n\n")

	pkg := strings.TrimSpace(path)
	if pkg != "" {
		return b.String() + detail(pkg)
	}

	if certs.Size() == 0 {
		b.WriteString("_No claims yet._\n")
		return b.String()
	}
	b.WriteString("| Package | Scope | Verdict | Proved | Assumed | Not covered | Premises | Vacuity | Attester |\n")
	b.WriteString("|---|---|---|---|---|---|---|---|---|\n")
	certs.Iterate("", "", func(_ string, v any) bool {
		c := v.(*Cert)
		b.WriteString(ufmt.Sprintf("| [%s](%s) | %s | %s | %d | %d | %d | %d | %s | %s |\n",
			c.PkgPath, ":"+c.PkgPath, c.Scope, c.Verdict,
			c.Proved, c.Assumed, c.NotCovered, c.Premises, c.Vacuity,
			short(c.attester.String())))
		return false
	})
	b.WriteString(ufmt.Sprintf("\n%d claims.\n", certs.Size()))
	return b.String()
}

func detail(pkgPath string) string {
	found := For(pkgPath)
	if len(found) == 0 {
		return "No claim for `" + pkgPath + "`.\n"
	}
	var b strings.Builder
	b.WriteString("## " + pkgPath + "\n\n")
	for _, c := range found {
		b.WriteString(ufmt.Sprintf("### %s by %s\n\n", c.Verdict, c.attester.String()))
		b.WriteString(c.Summary + "\n\n")
		b.WriteString(ufmt.Sprintf("- scope: %s\n", c.Scope))
		b.WriteString(ufmt.Sprintf("- source: `%s`\n", c.SrcHash))
		b.WriteString(ufmt.Sprintf("- prover: %s\n", c.Prover))
		b.WriteString(ufmt.Sprintf("- backend: %s\n", c.Backend))
		b.WriteString(ufmt.Sprintf("- proved %d, assumed %d, not covered %d, premises %d\n",
			c.Proved, c.Assumed, c.NotCovered, c.Premises))
		b.WriteString(ufmt.Sprintf("- vacuity: %s\n", c.Vacuity))
		b.WriteString(ufmt.Sprintf("- attested at height %d\n\n", c.height))
		if c.Scope == ScopeExcerpt {
			b.WriteString("> This claim covers an excerpt of the package, not the package as deployed.\n\n")
		}
		b.WriteString("Re-run it: `gnoprove -recheck cert.json <source>`\n\n")
	}
	return b.String()
}

func short(addr string) string {
	if len(addr) <= 12 {
		return addr
	}
	return addr[:6] + "..." + addr[len(addr)-4:]
}
