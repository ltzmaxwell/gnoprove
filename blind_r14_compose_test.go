package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// CRIT-05: Composed assume func must emit `mutates` whenever upstream mutates
// through a pointer/slice/map/ref-carrying parameter without explicit full
// ownership in requires, and downstream callers must havoc the arg's reach.
func TestR14Crit05ComposeMutatesAndDownstreamHavoc(t *testing.T) {
	dir := t.TempDir()
	src := `package up5a

type Box struct {
	X int
	Y int
}

// @ ensures result == 1
func Clobber(b *Box) int {
	b.X = 999
	return 1
}

// @ requires b != nil && owns(b.X)
// @ ensures  owns(b.X) && b.X == 999
func FramedMutate(b *Box) {
	b.X = 999
}

// @ requires b != nil && owns(b.X)
// @ ensures  owns(b.X) && result == 1
func PartialFramedMutate(b *Box) int {
	b.X = 1
	b.Y = 999
	return 1
}
`
	if err := os.WriteFile(filepath.Join(dir, "up.gno"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	spec, err := emitVerifiedSpec(dir, nil)
	if err != nil {
		t.Fatalf("emitVerifiedSpec failed: %v", err)
	}
	// Clobber mutates b.X without owns(b.X) -> must emit mutates.
	if !strings.Contains(spec, "assume func up5a.Clobber(b *up5a.Box) int\n  requires b != nil\n  ensures  result == 1\n  mutates\n") {
		t.Fatalf("expected Clobber to emit mutates:\n%s", spec)
	}
	// FramedMutate explicitly owns b.X (the only written field) -> no mutates needed.
	framedIdx := strings.Index(spec, "assume func up5a.FramedMutate")
	if framedIdx < 0 {
		t.Fatalf("missing FramedMutate in spec:\n%s", spec)
	}
	framedEnd := strings.Index(spec[framedIdx:], "\n\n")
	framedBlock := spec[framedIdx : framedIdx+framedEnd]
	if strings.Contains(framedBlock, "\n  mutates") {
		t.Fatalf("FramedMutate explicitly owns b.X and should not emit mutates:\n%s", framedBlock)
	}
	// PartialFramedMutate writes b.Y without owning b.Y -> must emit mutates.
	partIdx := strings.Index(spec, "assume func up5a.PartialFramedMutate")
	if partIdx < 0 {
		t.Fatalf("missing PartialFramedMutate in spec:\n%s", spec)
	}
	partBlock := spec[partIdx:]
	if !strings.Contains(partBlock, "\n  mutates") {
		t.Fatalf("PartialFramedMutate writes unframed b.Y and must emit mutates:\n%s", partBlock)
	}

	// Verify ghostAssume parses `mutates` and sets t.mutatesArgs + emits havoc on a real imported call.
	root := t.TempDir()
	upDir := filepath.Join(root, "gno.land", "p", "poc", "up5a")
	downDir := filepath.Join(root, "gno.land", "r", "poc", "down5a")
	specDir := filepath.Join(root, "specs", "poc")
	for _, d := range []string{upDir, downDir, specDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(upDir, "gnomod.toml"), []byte("module = \"gno.land/p/poc/up5a\"\ngno = \"0.9\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(upDir, "up.gno"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	upSpec, err := emitVerifiedSpec(upDir, nil)
	if err != nil {
		t.Fatalf("emitVerifiedSpec(upDir): %v", err)
	}
	if err := os.WriteFile(filepath.Join(specDir, "up5a.spec"), []byte(upSpec), 0o644); err != nil {
		t.Fatal(err)
	}
	downSrc := `package down5a

import "gno.land/p/poc/up5a"

// @ use "poc/up5a"

// @ ensures result == 1
func Victim() int {
	b := &up5a.Box{X: 1}
	_ = up5a.Clobber(b)
	return b.X
}
`
	if err := os.WriteFile(filepath.Join(downDir, "gnomod.toml"), []byte("module = \"gno.land/r/poc/down5a\"\ngno = \"0.9\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	downFile := filepath.Join(downDir, "down.gno")
	if err := os.WriteFile(downFile, []byte(downSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	origUserSpec := userSpeclib
	userSpeclib = filepath.Join(root, "specs")
	defer func() { userSpeclib = origUserSpec }()
	vpr, tr, err := translatePackage([]string{downFile}, false)
	if err != nil {
		t.Fatalf("translatePackage failed: %v", err)
	}
	if !tr.mutatesArgs["up5a_Clobber"] {
		t.Fatalf("expected tr.mutatesArgs[\"up5a_Clobber\"] == true")
	}
	if !strings.Contains(vpr, "a call with no contract can change this") {
		t.Fatalf("expected havoc after up5a.Clobber(b) call in Viper:\n%s", vpr)
	}
	if errs := selfCheck(vpr); len(errs) > 0 {
		t.Fatalf("selfCheck failed: %v", errs)
	}
}

// CRIT-06: Composed specs must enforce slice/map separation, type-alias
// pointer separation, and fail closed on unframed multi-hop container aliasing.
func TestR14Crit06ComposeSliceMapAliasAndNestedSeparation(t *testing.T) {
	dir := t.TempDir()
	src := `package up5c

type Box struct {
	X int
}
type BoxAlias = Box

type Holder struct {
	Buf []int
}

// @ ensures result == 1
func SliceClash(a []int, b []int) int {
	if len(a) == 0 || len(b) == 0 {
		return 1
	}
	a[0] = 1
	b[0] = 2
	return a[0]
}

// @ ensures result == 1
func ByteAliasSliceClash(a []byte, b []uint8) int {
	if len(a) == 0 || len(b) == 0 {
		return 1
	}
	a[0] = 1
	b[0] = 2
	return int(a[0])
}

// @ ensures result == 1
func MapClash(a map[string]int, b map[string]int) int {
	if a == nil || b == nil {
		return 1
	}
	a["k"] = 1
	b["k"] = 2
	return a["k"]
}

// @ ensures result == 1
func PtrAliasClash(a *Box, b *BoxAlias) int {
	a.X = 1
	b.X = 2
	return a.X
}

// @ ensures result == 1
func NestedSliceClash(h1 *Holder, h2 *Holder) int {
	if len(h1.Buf) == 0 || len(h2.Buf) == 0 {
		return 1
	}
	h1.Buf[0] = 1
	h2.Buf[0] = 2
	return h1.Buf[0]
}
`
	if err := os.WriteFile(filepath.Join(dir, "up.gno"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	spec, err := emitVerifiedSpec(dir, nil)
	if err != nil {
		t.Fatalf("emitVerifiedSpec failed: %v", err)
	}
	extractBlock := func(header string) string {
		i := strings.Index(spec, header)
		if i < 0 {
			t.Fatalf("missing %q in spec:\n%s", header, spec)
		}
		rest := spec[i:]
		if j := strings.Index(rest, "\n\n"); j >= 0 {
			return rest[:j]
		}
		return rest
	}
	scBlk := extractBlock("assume func up5c.SliceClash")
	if !strings.Contains(scBlk, "requires ownsAll(a)") || !strings.Contains(scBlk, "requires ownsAll(b)") {
		t.Fatalf("SliceClash must require ownsAll(a) and ownsAll(b):\n%s", scBlk)
	}
	baBlk := extractBlock("assume func up5c.ByteAliasSliceClash")
	if !strings.Contains(baBlk, "requires ownsAll(a)") || !strings.Contains(baBlk, "requires ownsAll(b)") {
		t.Fatalf("ByteAliasSliceClash must canonicalize byte/uint8 and require ownsAll(a), ownsAll(b):\n%s", baBlk)
	}
	mcBlk := extractBlock("assume func up5c.MapClash")
	if !strings.Contains(mcBlk, "requires a != b") || !strings.Contains(mcBlk, "owns(a)") || !strings.Contains(mcBlk, "owns(b)") {
		t.Fatalf("MapClash must require a != b and owns(a)/owns(b):\n%s", mcBlk)
	}
	paBlk := extractBlock("assume func up5c.PtrAliasClash")
	if !strings.Contains(paBlk, "requires a != b") {
		t.Fatalf("PtrAliasClash must resolve type alias BoxAlias=Box and require a != b:\n%s", paBlk)
	}
	nsBlk := extractBlock("assume func up5c.NestedSliceClash")
	if strings.Contains(nsBlk, "result == 1") {
		t.Fatalf("NestedSliceClash with unframed multi-hop Buf[0] access must drop ensures:\n%s", nsBlk)
	}
}

// CRIT-07: Composed specs must fail closed (drop ensures) on `raw requires`,
// `raw preserves`, or any unrecognized precondition directive, while still
// permitting `raw ensures` to be safely dropped without dropping valid ensures.
func TestR14Crit07ComposeRawRequiresDropsEnsures(t *testing.T) {
	dir := t.TempDir()
	src := `package up5e

// @ raw requires x > 0
// @ ensures result > 0
func PosRawReq(x int) int {
	return x
}

// @ raw preserves x > 0
// @ ensures result > 0
func PosRawPres(x int) int {
	return x
}

// @ raw ensures res0 >= 0
// @ ensures result == x + 1
func SafeRawEns(x int) int {
	return x + 1
}
`
	if err := os.WriteFile(filepath.Join(dir, "up.gno"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	spec, err := emitVerifiedSpec(dir, nil)
	if err != nil {
		t.Fatalf("emitVerifiedSpec failed: %v", err)
	}
	extractBlock := func(header string) string {
		i := strings.Index(spec, header)
		if i < 0 {
			t.Fatalf("missing %q in spec:\n%s", header, spec)
		}
		rest := spec[i:]
		if j := strings.Index(rest, "\n\n"); j >= 0 {
			return rest[:j]
		}
		return rest
	}
	if blk := extractBlock("assume func up5e.PosRawReq"); strings.Contains(blk, "result > 0") {
		t.Fatalf("PosRawReq dropped raw requires and MUST drop ensures:\n%s", blk)
	}
	if blk := extractBlock("assume func up5e.PosRawPres"); strings.Contains(blk, "result > 0") {
		t.Fatalf("PosRawPres dropped raw preserves and MUST drop ensures:\n%s", blk)
	}
	if blk := extractBlock("assume func up5e.SafeRawEns"); !strings.Contains(blk, "ensures  result == x + 1") {
		t.Fatalf("SafeRawEns should keep non-raw ensures when only raw ensures is dropped:\n%s", blk)
	}
}
