package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestEmptyBodyFunctionIsNotDroppedAsStub pins the soundness fix in decls.go:
// an empty-body function (`func f(x int) {}`) MUST be emitted with a `{}` body
// so the prover checks its postconditions (never silently dropped as a bodiless
// assumed stub).
func TestEmptyBodyFunctionIsNotDroppedAsStub(t *testing.T) {
	src := `package p

// @ ensures x > 0
func EmptyGuard(x int) {}

// @ ensures x > 0
func EmptyWithComment(x int) {
	// guard deleted by mutant
}
`
	vpr, refused := translateSrc(t, src)
	if len(refused) != 0 {
		t.Fatalf("unexpected refusals: %v", refused)
	}
	for _, fn := range []string{"EmptyGuard", "EmptyWithComment"} {
		idx := strings.Index(vpr, "method "+fn+"(")
		if idx < 0 {
			t.Fatalf("missing method %s in:\n%s", fn, vpr)
		}
		rest := vpr[idx:]
		next := strings.Index(rest[1:], "\nmethod ")
		if next > 0 {
			rest = rest[:next+1]
		}
		if !strings.Contains(rest, "{\n") {
			t.Fatalf("method %s was emitted without a body (soundness bug!):\n%s", fn, rest)
		}
	}
}

// TestDetectDomainRootsThirdPartyRepo verifies that a third-party Gno repo laid
// out as `<repo>/contract/p/...` and `<repo>/contract/r/...` (like GnoSwap)
// automatically resolves sibling `gno.land/...` imports via gnomod.toml.
func TestDetectDomainRootsThirdPartyRepo(t *testing.T) {
	setGnoRoot(t)
	tmp := t.TempDir()
	pDir := filepath.Join(tmp, "contract", "p", "acme", "lib", "v1")
	rDir := filepath.Join(tmp, "contract", "r", "acme", "app", "v1")
	if err := os.MkdirAll(pDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(rDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pDir, "gnomod.toml"), []byte("module = \"gno.land/p/acme/lib/v1\"\ngno = \"0.9\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pDir, "lib.gno"), []byte("package lib\n\nconst Answer = 42\n\nfunc Helper() int { return Answer }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(rDir, "gnomod.toml"), []byte("module = \"gno.land/r/acme/app/v1\"\ngno = \"0.9\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	appFile := filepath.Join(rDir, "app.gno")
	appSrc := "package app\n\nimport \"gno.land/p/acme/lib/v1\"\n\n// @ ensures result == 42\nfunc Get() int { return lib.Answer }\n"
	if err := os.WriteFile(appFile, []byte(appSrc), 0o644); err != nil {
		t.Fatal(err)
	}

	vpr, tr, err := translatePackage([]string{appFile}, false)
	if err != nil {
		t.Fatalf("translatePackage: %v", err)
	}
	if refs := tr.refusals(); len(refs) > 0 {
		t.Fatalf("unexpected refusals resolving third-party gno.land import: %v", refs)
	}
	if !strings.Contains(vpr, "res0 := 42") {
		t.Fatalf("expected constant lib.Answer == 42 to resolve from sibling repo:\n%s", vpr)
	}
}

// TestInertUfmtCallBasicOnly verifies that ufmt.Errorf with basic/address
// arguments uses an inert non-reentering stub, while a user-defined struct
// argument (which may implement Stringer) still triggers dynamic havoc.
func TestInertUfmtCallBasicOnly(t *testing.T) {
	setGnoRoot(t)
	tmp := t.TempDir()
	specDir := filepath.Join(tmp, "speclib", "local")
	if err := os.MkdirAll(specDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(specDir, "ufmt.spec"), []byte(
		"assume func ufmt.Errorf(format string, a ...any) error\n",
	), 0o644); err != nil {
		t.Fatal(err)
	}
	oldSpeclib := userSpeclib
	userSpeclib = filepath.Join(tmp, "speclib")
	defer func() { userSpeclib = oldSpeclib }()

	src := `package p

// @ use "local/ufmt"

import ufmt "gno.land/p/nt/ufmt/v0"

type Custom struct { n int }

// @ ensures result != nil
func BasicErr(a address, s string) error {
	return ufmt.Errorf("%s: %s", s, a)
}

func CustomErr(c Custom) error {
	return ufmt.Errorf("%v", c)
}
`
	vpr, refused := translateSrc(t, src)
	if len(refused) != 0 {
		t.Fatalf("unexpected refusals: %v", refused)
	}
	if !strings.Contains(vpr, "ufmt_Errorf_3_inert(") {
		t.Errorf("expected BasicErr to call ufmt_Errorf_3_inert:\n%s", vpr)
	}
	if !strings.Contains(vpr, "ufmt_Errorf_2(") {
		t.Errorf("expected CustomErr with struct arg to use non-inert ufmt_Errorf_2:\n%s", vpr)
	}
}

// TestMultiInitGenesis verifies that a multi-file package with multiple init()
// functions and package-level invariants emits a combined init_genesis() method
// executing all init bodies in order and checking every invariant on exit.
func TestMultiInitGenesis(t *testing.T) {
	dir := t.TempDir()
	f1 := filepath.Join(dir, "a.gno")
	f2 := filepath.Join(dir, "b.gno")
	src1 := `package multi

// @ invariant ready && count >= 0

var (
	ready bool
	count int64
)

func init() {
	ready = true
}

// @ ensures result >= 0
func Get() int64 {
	return count
}
`
	src2 := `package multi

var label string

func init() {
	label = "ok"
}
`
	if err := os.WriteFile(f1, []byte(src1), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(f2, []byte(src2), 0o644); err != nil {
		t.Fatal(err)
	}
	vpr, tr, err := translatePackage([]string{f1, f2}, false)
	if err != nil {
		t.Fatalf("translatePackage: %v", err)
	}
	if refs := tr.refusals(); len(refs) != 0 {
		t.Fatalf("unexpected refusals: %v", refs)
	}
	if faults := selfCheck(vpr); len(faults) != 0 {
		t.Fatalf("selfCheck faults: %v", faults)
	}
	if !strings.Contains(vpr, "method init_genesis()") {
		t.Fatalf("expected combined method init_genesis() in Viper output:\n%s", vpr)
	}
	if !strings.Contains(vpr, "globals().glob_ready := false") || !strings.Contains(vpr, "globals().glob_count := 0") {
		t.Fatalf("expected zero-initialization of globals in init_genesis():\n%s", vpr)
	}
}
