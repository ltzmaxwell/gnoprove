package main

import (
	_ "embed"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

//go:embed docs/ci-audit.yml
var embeddedCIAuditWorkflow []byte

//go:embed skills/gnoprove-realm/SKILL.md
var embeddedRealmSkill []byte

const defaultGnoproveTOML = `# gnoprove.toml — project-wide formal verification configuration
# Run all targets:        gnoprove -config gnoprove.toml
# Generate a starter spec: gnoprove -init-spec -o specs/realm.spec.gno path/to/realm.gno

[defaults]
verify = true
vacuity = true
strict_ai = true
check_overflow = true
auto_fold = true
counterexample = true
warm = true

[[target]]
name = "example-realm"
path = "path/to/your/realm.gno"
spec = "specs/realm.spec.gno"
`

// runInit scaffolds a GitHub Actions SARIF audit workflow, starter gnoprove.toml,
// and AI skill guide into dir without overwriting existing files.
func runInit(dir string, w io.Writer) error {
	if dir == "" {
		dir = "."
	}
	files := []struct {
		rel  string
		data []byte
	}{
		{filepath.Join(".github", "workflows", "gnoprove-audit.yml"), embeddedCIAuditWorkflow},
		{"gnoprove.toml", []byte(defaultGnoproveTOML)},
		{filepath.Join(".gnoprove", "SKILL.md"), embeddedRealmSkill},
	}
	for _, f := range files {
		dst := filepath.Join(dir, f.rel)
		if _, err := os.Stat(dst); err == nil {
			fmt.Fprintf(w, "skipped %s (already exists)\n", f.rel)
			continue
		}
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(dst, f.data, 0o644); err != nil {
			return err
		}
		fmt.Fprintf(w, "created %s\n", f.rel)
	}
	fmt.Fprintln(w, "next: generate a rules file with `gnoprove -init-spec -o specs/realm.spec.gno path/to/realm.gno`, then run `gnoprove -config gnoprove.toml`")
	return nil
}
