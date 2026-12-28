package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestBlindAuditR7_I1_SplitBrainSameShapeStructConversion pins that:
// 1. Converting between pointers to two distinct named structs (*A <-> *B)
//    is refused when their field models diverge (e.g. one field is boxed via
//    &b.X while the same-shape sibling is scalar), preventing split-brain heap
//    fields on the same Viper Ref.
// 2. Even without an explicit conversion, viperFieldKey keys on shape + Go
//    field name (ignoring : Int vs : Ref), so paramAliasPremises still emits a
//    separation premise for same-shape struct pointer parameters.
func TestBlindAuditR7_I1_SplitBrainSameShapeStructConversion(t *testing.T) {
	t.Run("divergent_ptr_conversion_refused", func(t *testing.T) {
		dir := t.TempDir()
		src := `package p

type A struct {
	X int
}

type B struct {
	X int
}

// @ requires b != nil && owns(b.X)
func addrB(b *B) *int {
	return &b.X
}

// @ requires a != nil && b != nil && owns(a.X) && owns(b.X)
// @ ensures res0 == 1
func SplitBrain(a *A, b *B) int {
	if a == (*A)(b) {
		a.X = 1
		b.X = 2
		return a.X
	}
	return 1
}
`
		path := filepath.Join(dir, "p.gno")
		if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		_, tr, err := translatePackage([]string{path}, false)
		if err != nil {
			t.Fatal(err)
		}
		refs := strings.Join(tr.refusals(), "\n")
		if !strings.Contains(refs, "converting a *B to *A is unsupported") {
			t.Fatalf("expected divergent *B -> *A conversion to be refused, got refusals:\n%s", refs)
		}
	})

	t.Run("divergent_same_shape_params_get_separation_premise", func(t *testing.T) {
		dir := t.TempDir()
		src := `package p

type A struct {
	X int
}

type B struct {
	X int
}

// @ requires b != nil && owns(b.X)
func addrB(b *B) *int {
	return &b.X
}

// @ requires a != nil && b != nil && owns(a.X) && owns(b.X)
// @ ensures res0 == 1
func SplitParams(a *A, b *B) int {
	a.X = 1
	b.X = 2
	return a.X
}
`
		path := filepath.Join(dir, "p.gno")
		if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		_, tr, err := translatePackage([]string{path}, false)
		if err != nil {
			t.Fatal(err)
		}
		premises := strings.Join(tr.premises, "\n")
		if !strings.Contains(premises, "a != b assumed by SplitParams") && !strings.Contains(premises, "b != a assumed by SplitParams") {
			t.Fatalf("expected separation premise between a and b on same-shape field X, got premises:\n%s", premises)
		}
	})
}

// TestBlindAuditR7_I2_ShadowedNilTrueFalse pins that shadowed predeclared
// identifiers `nil`, `true`, and `false` (as parameters, locals, package vars,
// or types) are refused: a rule could not tell them from Gno's own.
func TestBlindAuditR7_I2_ShadowedNilTrueFalse(t *testing.T) {
	for name, src := range map[string]string{
		"param":    "type Box struct {\n\tX int\n}\n\n// @ nopanic\n// @ ensures res0 == true\nfunc Bug(nil *Box) bool {\n\tvar p *Box\n\treturn p == nil\n}\n",
		"slice":    "func CopyNil(nil []int) []int {\n\treturn []int(nil)\n}\n",
		"package":  "var true = false\n\nfunc ReadShadowed() bool {\n\treturn true\n}\n",
		"receiver": "type Box struct {\n\tX int\n}\n\nfunc (nil *Box) Get() int { return nil.X }\n",
		"range":    "func Sum(xs []int) (n int) {\n\tfor _, false := range xs {\n\t\tn += false\n\t}\n\treturn n\n}\n",
		"literal":  "func F(xs []int) int {\n\tf := func(true int) int { return true }\n\treturn f(1)\n}\n",
	} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "p.gno")
			if err := os.WriteFile(path, []byte("package p\n\n"+src), 0o644); err != nil {
				t.Fatal(err)
			}
			_, tr, err := translatePackage([]string{path}, false)
			if err != nil {
				t.Fatal(err)
			}
			if refs := strings.Join(tr.refusals(), "\n"); !strings.Contains(refs, "a meaning of its own here") {
				t.Fatalf("not refused: %s", refs)
			}
		})
	}
}

// TestBlindAuditR7_I3_LatchShadowedTrueFalseAndNonRealmPure pins that
// entryEnforcesLatch rejects shadowed `true`/`false` in guard conditions,
// non-realm methods named `Address()` in leading pure checks, and local
// function variables shadowing a package guard helper.
func TestBlindAuditR7_I3_LatchShadowedTrueFalseAndNonRealmPure(t *testing.T) {
	t.Run("shadowed_true_param_flagged_on_premises", func(t *testing.T) {
		dir := t.TempDir()
		src := `// @ noreentry locked
package r

var locked bool
var balance int

// @ requires !locked
func Sneaky(true bool) {
	if locked == true {
		panic("locked")
	}
	balance = 999
}

// @ requires !locked && fn != nil
func Main(fn func()) {
	if locked {
		panic("locked")
	}
	locked = true
	balance = 1
	fn()
	locked = false
}
`
		path := filepath.Join(dir, "r.gno")
		if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		_, tr, err := translatePackage([]string{path}, false)
		if err != nil {
			t.Fatal(err)
		}
		premises := strings.Join(tr.premises, "\n")
		if !strings.Contains(premises, "noreentry locked: exported entry Sneaky") {
			t.Fatalf("expected Sneaky(true bool) to be flagged as lacking a runtime latch guard, got premises:\n%s", premises)
		}
	})

	t.Run("non_realm_Address_method_before_latch_flagged", func(t *testing.T) {
		dir := t.TempDir()
		src := `// @ noreentry locked
package r

var locked bool
var balance int

type evil struct{ Val int }

// @ requires e != nil && owns(e.Val)
// @ ensures  owns(e.Val)
func (e *evil) Address() string {
	e.Val = 999
	return "ok"
}

// @ requires !locked && e != nil && owns(e.Val)
// @ ensures  owns(e.Val)
func Sneaky(e *evil) {
	if e.Address() == "" {
		panic("bad")
	}
	if locked {
		panic("locked")
	}
	balance = 1
}

// @ requires !locked && fn != nil
func Main(fn func()) {
	if locked {
		panic("locked")
	}
	locked = true
	balance = 1
	fn()
	locked = false
}
`
		path := filepath.Join(dir, "r.gno")
		if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		_, tr, err := translatePackage([]string{path}, false)
		if err != nil {
			t.Fatal(err)
		}
		premises := strings.Join(tr.premises, "\n")
		if !strings.Contains(premises, "noreentry locked: exported entry Sneaky") {
			t.Fatalf("expected non-realm e.Address() before latch to be flagged on premises, got:\n%s", premises)
		}
	})
}

// TestBlindAuditR7_I4_ShadowedIntTypeFunctionCall pins that a user function
// shadowing a predeclared integer type name (`byte`, `rune`, `uint8`, ...) is
// translated as a real function call (and checked by `// @ nopanic`) rather
// than hijacked as an integer type conversion.
func TestBlindAuditR7_I4_ShadowedIntTypeFunctionCall(t *testing.T) {
	dir := t.TempDir()
	src := `package p

func byte(x int) int {
	return x + 1
}

// @ nopanic
// @ ensures res0 == 5
func Bug() int {
	return byte(5)
}
`
	path := filepath.Join(dir, "p.gno")
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	_, tr, err := translatePackage([]string{path}, false)
	if err != nil {
		t.Fatal(err)
	}
	refs := strings.Join(tr.refusals(), "\n")
	if !strings.Contains(refs, "nopanic Bug calls byte, which is not nopanic") {
		t.Fatalf("expected nopanic refusal on shadowed byte(5) call, got refusals:\n%s", refs)
	}
}

// TestBlindAuditR7_I5_ShadowedMakeNewAndFreshMapPtr pins that shadowed `make`
// and `new` functions do not pass `freshMap` / `freshPtr`, so globals initialized
// via them are marked shared (`globalMap == false` / `globalShare == true`) and
// cannot falsely assume distinctness from aliased globals.
func TestBlindAuditR7_I5_ShadowedMakeNewAndFreshMapPtr(t *testing.T) {
	t.Run("shadowed_make_marks_global_map_shared", func(t *testing.T) {
		dir := t.TempDir()
		src := `package p

var m1 = map[int]int{}
var m2 = make(m1)

func make(m map[int]int) map[int]int {
	return m
}

// @ ensures res0 == 1
func Bug() int {
	m1[0] = 1
	m2[0] = 2
	return m1[0]
}
`
		path := filepath.Join(dir, "p.gno")
		if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		_, tr, err := translatePackage([]string{path}, false)
		if err != nil {
			t.Fatal(err)
		}
		if tr.globalMap["m2"] {
			t.Fatalf("expected m2 initialized via shadowed make(m1) to have globalMap[m2] == false")
		}
		if !tr.globalShare["m2"] {
			t.Fatalf("expected m2 initialized via shadowed make(m1) to have globalShare[m2] == true")
		}
	})

	t.Run("shadowed_new_marks_global_ptr_shared", func(t *testing.T) {
		dir := t.TempDir()
		src := `package p

type Box struct{ X int }

var a = &Box{}
var b = new(a)

func new(p *Box) *Box {
	return p
}

// @ ensures res0 == 1
func Bug() int {
	a.X = 1
	b.X = 2
	return a.X
}
`
		path := filepath.Join(dir, "p.gno")
		if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		_, tr, err := translatePackage([]string{path}, false)
		if err != nil {
			t.Fatal(err)
		}
		if !tr.globalShare["b"] {
			t.Fatalf("expected b initialized via shadowed new(a) to have globalShare[b] == true")
		}
	})
}
