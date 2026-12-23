package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// Gno has one type for byte and uint8, and for rune and int32, however deep
// they sit; the VM says each pair below is equal, so each must share one tag.
func TestTypeIdentityResolvesByteAndRune(t *testing.T) {
	for name, pair := range map[string][2]string{
		"pointer":    {"byte", "uint8"},
		"rune":       {"rune", "int32"},
		"pointer2":   {"*byte", "*uint8"},
		"slice":      {"[]byte", "[]uint8"},
		"array":      {"[2]byte", "[2]uint8"},
		"map":        {"map[string]rune", "map[string]int32"},
		"func":       {"func(byte) rune", "func(uint8) int32"},
		"paramnames": {"func(a int) int", "func(b int) int"},
		"struct":     {"struct{ B byte }", "struct{ B uint8 }"},
		"interface":  {"interface{ M(byte) }", "interface{ M(uint8) }"},
		"any":        {"[]any", "[]interface{}"},
	} {
		if tags := nilTags(t, pair[0], pair[1]); tags[0] != tags[1] {
			t.Errorf("%s: *%s and *%s have tags %s and %s, want one", name, pair[0], pair[1], tags[0], tags[1])
		}
	}
	for _, pair := range [][2]string{{"byte", "int8"}, {"[2]byte", "[3]byte"}, {"func(byte)", "func(rune)"}} {
		if tags := nilTags(t, pair[0], pair[1]); tags[0] == tags[1] {
			t.Errorf("*%s and *%s share tag %s, want two", pair[0], pair[1], tags[0])
		}
	}
}

var (
	nilBoxUse = regexp.MustCompile(`\([xy] == null \? (nilBox_\w+)\(\)`)
	nilBoxTag = regexp.MustCompile(`typeOf\((nilBox_\w+)\(\)\) == (\d+)`)
)

// nilTags gives the type tags that any(x) and any(y) carry for nil x *a, y *b.
func nilTags(t *testing.T, a, b string) [2]string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "p.gno")
	src := "package p\n\nfunc F(x *" + a + ", y *" + b + ") bool {\n\treturn any(x) == any(y)\n}\n"
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	vpr, tr, err := translatePackage([]string{path}, false)
	if err != nil {
		t.Fatal(err)
	}
	if r := tr.refusals(); len(r) > 0 {
		t.Fatalf("*%s, *%s refused: %v", a, b, r)
	}
	tag := map[string]string{}
	for _, m := range nilBoxTag.FindAllStringSubmatch(vpr, -1) {
		tag[m[1]] = m[2]
	}
	uses := nilBoxUse.FindAllStringSubmatch(vpr, -1)
	if len(uses) < 2 || tag[uses[0][1]] == "" || tag[uses[1][1]] == "" {
		t.Fatalf("*%s, *%s: no nil boxes in the comparison:\n%s", a, b, body(vpr, "method F("))
	}
	return [2]string{tag[uses[0][1]], tag[uses[1][1]]}
}

// The prover must reject every false claim in the two seeds and still accept
// the true ones beside them.
func TestTypeIdentityFalseClaimsRejected(t *testing.T) {
	requireProver(t)
	rejectsEveryClaim(t, "fp47_type_identity")
	rejectsEveryClaim(t, "fp47_any_reach")
	good := filepath.Join(t.TempDir(), "good.gno")
	if err := os.WriteFile(good, []byte(typeIdentityTrue), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, res := proveUncached(t, good); res.code != 0 {
		t.Errorf("true claims rejected:\n%s", res.text)
	}
}

// FP-48: a parameter or result that takes a built-in's name is not the built-in.
func TestReusedNameFalseClaimsRejected(t *testing.T) {
	requireProver(t)
	rejectsEveryClaim(t, "fp48_reused_name")
}

// FP-49, FP-52, FP-53, FP-55: a name in a rule or in code means what Go says it means.
func TestNameMeaningFalseClaimsRejected(t *testing.T) {
	requireProver(t)
	for _, seed := range []string{"fp49_captured_rule", "fp52_dead_local", "fp53_float_rule", "fp55_var_reuse"} {
		rejectsEveryClaim(t, seed)
	}
}

var seedFunc = regexp.MustCompile(`(?m)^func (\w+)\(`)

func rejectsEveryClaim(t *testing.T, seed string) {
	t.Helper()
	path := filepath.Join("testdata/hunt-seeds", seed, "a.gno")
	src, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	vpr, res := proveUncached(t, path)
	for _, m := range seedFunc.FindAllStringSubmatch(string(src), -1) {
		start, end := methodLineRange(strings.Split(vpr, "\n"), m[1])
		if start == 0 {
			t.Fatalf("%s: no method %s", seed, m[1])
		}
		if !siliconOutputHasErrorInMethod(res.text, m[1], start, end) {
			t.Errorf("%s: false claim of %s was accepted:\n%s", seed, m[1], res.text)
		}
	}
}

func proveUncached(t *testing.T, path string) (string, siliconResult) {
	t.Helper()
	oldNoCache := noCache
	noCache = true
	defer func() { noCache = oldNoCache }()
	vpr, tr, err := translatePackage([]string{path}, false)
	if err != nil {
		t.Fatal(err)
	}
	if r := tr.refusals(); len(r) > 0 {
		t.Fatalf("%s refused: %v", path, r)
	}
	vp := filepath.Join(t.TempDir(), "a.vpr")
	if err := os.WriteFile(vp, []byte(vpr), 0o644); err != nil {
		t.Fatal(err)
	}
	res := backendRun(vp, "")
	if res.timedOut {
		t.Fatalf("%s timed out:\n%s", path, res.stderr)
	}
	return vpr, res
}

const typeIdentityTrue = `package a

// @ ensures result
func Same() bool { var x *rune; var y *int32; return any(x) == any(y) }

// @ ensures result
func Differ() bool { var x *byte; var y *int8; return any(x) != any(y) }

type Seq interface{ Next() int }

type Board struct {
	ID   int
	Meta any
	Args []interface{}
	Seq  Seq
}

// @ requires b != nil && owns(*b) && b.Seq != nil
// @ ensures acc(b.ID) && b.ID == 5
func After(b *Board) {
	b.Seq.Next()
	b.ID = 5
}
`
