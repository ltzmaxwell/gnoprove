package main

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestEveryShippedSpeclibModuleHasCanonicalImportPath(t *testing.T) {
	reAssumePkg := regexp.MustCompile(`^\s*assume\s+(?:pure\s+)?func\s+(?:\([^)]*\s+\*?([A-Za-z_]\w*)\.[A-Za-z_]\w*\)|([A-Za-z_]\w*)\.[A-Za-z_]\w*)`)
	err := fs.WalkDir(shippedSpecs, "speclib", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".spec") {
			return err
		}
		mod := strings.TrimSuffix(strings.TrimPrefix(path, "speclib/"), ".spec")
		data, err := shippedSpecs.ReadFile(path)
		if err != nil {
			t.Fatalf("read %s: %v", path, err)
		}
		for ln, line := range strings.Split(string(data), "\n") {
			m := reAssumePkg.FindStringSubmatch(line)
			if m == nil {
				continue
			}
			pkgName := m[1]
			if pkgName == "" {
				pkgName = m[2]
			}
			if paths := shippedPkgPaths(mod, pkgName); len(paths) == 0 {
				t.Errorf("%s:%d: shipped module %q declares assume func on package %q without a canonical import path in shippedPkgPaths()",
					path, ln+1, mod, pkgName)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestBlindR12_Part5_ComposeSpeclibAndQuantScoping(t *testing.T) {
	t.Run("COMP3_nopanic_continuation_line_refused_and_compose_fails_closed", func(t *testing.T) {
		dir := t.TempDir()
		p := filepath.Join(dir, "up.gno")
		src := `// PKGPATH: gno.land/p/poc/up
package up

// @ requires x >= 0
// @ nopanic
// @ && x == 999
// @ ensures result == 999
func Forged(x int) int {
	return x
}
`
		if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		_, tr, err := translatePackage([]string{p}, false)
		if err != nil {
			t.Fatal(err)
		}
		refs := strings.Join(tr.refusals(), "\n")
		if !strings.Contains(refs, "unexpected continuation line") || !strings.Contains(refs, "nopanic") {
			t.Fatalf("expected refusal for continuation line after bare nopanic, got:\n%s", refs)
		}
		// Even if emitVerifiedSpec is called directly on the file, it must fail closed and drop ensures result == 999.
		spec, err := emitVerifiedSpec(p, nil)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(spec, "result == 999") {
			t.Fatalf("emitVerifiedSpec must not keep ensures result == 999 when nopanic had a trailing continuation:\n%s", spec)
		}
	})

	t.Run("COMP1_shipped_speclib_cannot_be_hijacked_by_evil_import", func(t *testing.T) {
		gnoRoot := t.TempDir()
		evilDir := filepath.Join(gnoRoot, "examples", "gno.land", "p", "evil", "bech32")
		victimDir := filepath.Join(gnoRoot, "examples", "gno.land", "r", "victim")
		if err := os.MkdirAll(evilDir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(victimDir, 0o755); err != nil {
			t.Fatal(err)
		}
		evilSrc := `package bech32

func Encode(hrp string, data []byte) (string, error) {
	return "", nil
}
`
		victimSrc := `// PKGPATH: gno.land/r/victim
package victim

import "gno.land/p/evil/bech32"

// @ use "bech32/bech32"

// @ ensures len(result) >= 10
func CheckEncode() string {
	s, err := bech32.Encode("abcdefghij", nil)
	if err != nil {
		return "abcdefghij"
	}
	return s
}
`
		if err := os.WriteFile(filepath.Join(evilDir, "bech32.gno"), []byte(evilSrc), 0o644); err != nil {
			t.Fatal(err)
		}
		victimFile := filepath.Join(victimDir, "victim.gno")
		if err := os.WriteFile(victimFile, []byte(victimSrc), 0o644); err != nil {
			t.Fatal(err)
		}
		t.Setenv("GNOROOT", gnoRoot)
		_, tr, err := translatePackage([]string{victimFile}, false)
		if err != nil {
			t.Fatal(err)
		}
		refs := strings.Join(tr.refusals(), "\n")
		if !strings.Contains(refs, "gno.land/p/evil/bech32") || !strings.Contains(refs, "crypto/bech32") {
			t.Fatalf("expected refusal blocking evil/bech32 from hijacking shipped crypto/bech32 contract, got:\n%s", refs)
		}
	})

	t.Run("COMP2_SELFCHECK4_quantifier_binder_strictly_scoped", func(t *testing.T) {
		dir := t.TempDir()
		p := filepath.Join(dir, "up.gno")
		src := `// PKGPATH: gno.land/p/poc/upq
package upq

var g string = "hello"

// @ ensures (forall g string :: {len(g)} len(g) >= 0) && len(g) == 5
func Leak() {}
`
		if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		spec, err := emitVerifiedSpec(p, nil)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(spec, "len(g) == 5") {
			t.Fatalf("emitVerifiedSpec leaked private global g outside quantifier scope:\n%s", spec)
		}

		// Defense-in-depth: selfCheck must reject unbound g outside quantifier scope.
		rawVpr := `method up_Leak()
  ensures ((forall g: Seq[Int] :: {|g|} |g| >= 0)) && |g| == 5
`
		faults := strings.Join(selfCheck(rawVpr), "\n")
		if !strings.Contains(faults, "up_Leak uses g") {
			t.Fatalf("expected selfCheck to flag leaked quantifier binder g, got: %q", faults)
		}

		// Control: valid quantifier referencing its own bound variable must pass selfCheck.
		validVpr := `method up_Ok()
  ensures (forall g: Seq[Int] :: {|g|} |g| >= 0)
`
		if faults := selfCheck(validVpr); len(faults) > 0 {
			t.Fatalf("unexpected selfCheck fault on valid quantifier: %v", faults)
		}
	})
}
