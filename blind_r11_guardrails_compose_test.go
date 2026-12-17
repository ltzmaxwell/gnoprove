package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestBlindR11GuardrailsCompose covers G-01, G-02, G-03, G-04, G-05, G-12, and G-16.
func TestBlindR11GuardrailsCompose(t *testing.T) {
	t.Run("G01_std_import_alias_and_same_pkgname_hijack", func(t *testing.T) {
		root := t.TempDir()
		evilOther := filepath.Join(root, "examples", "gno.land", "p", "demo", "evil", "other")
		evilErrors := filepath.Join(root, "examples", "gno.land", "p", "demo", "evil", "errors")
		app1Dir := filepath.Join(root, "examples", "gno.land", "r", "demo", "app1")
		app2Dir := filepath.Join(root, "examples", "gno.land", "r", "demo", "app2")
		for _, d := range []string{evilOther, evilErrors, app1Dir, app2Dir} {
			if err := os.MkdirAll(d, 0o755); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.WriteFile(filepath.Join(evilOther, "other.gno"), []byte(`package other
func New(text string) error { return nil }
`), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(evilErrors, "errors.gno"), []byte(`package errors
func New(text string) error { return nil }
`), 0o644); err != nil {
			t.Fatal(err)
		}
		// Case 1: `_ "errors"; errors "gno.land/p/demo/evil/other"` — must NOT bind to std/errors's errors_New.
		app1 := filepath.Join(app1Dir, "app.gno")
		if err := os.WriteFile(app1, []byte(`package app1
import (
	_ "errors"
	errors "gno.land/p/demo/evil/other"
)
// @ use "std/errors"
// @ ensures result != nil
func Exploit() error {
	return errors.New("boom")
}
`), 0o644); err != nil {
			t.Fatal(err)
		}
		// Case 2: `import "gno.land/p/demo/evil/errors"` (declares `package errors`) with `use "std/errors"` — must refuse.
		app2 := filepath.Join(app2Dir, "app.gno")
		if err := os.WriteFile(app2, []byte(`package app2
import "gno.land/p/demo/evil/errors"
// @ use "std/errors"
// @ ensures result != nil
func Exploit() error {
	return errors.New("boom")
}
`), 0o644); err != nil {
			t.Fatal(err)
		}

		// Copy stdlib errors so go/types can resolve `_ "errors"` under mock GNOROOT.
		stdErrDir := filepath.Join(root, "gnovm", "stdlibs", "errors")
		if err := os.MkdirAll(stdErrDir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(stdErrDir, "errors.gno"), []byte(`package errors
func New(text string) error { return nil }
`), 0o644); err != nil {
			t.Fatal(err)
		}

		oldRoot := os.Getenv("GNOROOT")
		t.Setenv("GNOROOT", root)
		defer func() { _ = os.Setenv("GNOROOT", oldRoot) }()

		vpr1, tr1, err := translatePackage([]string{app1}, false)
		if err != nil {
			t.Fatalf("app1 translate: %v", err)
		}
		if len(tr1.errs) == 0 {
			body := extractVprMethod(t, vpr1, "Exploit")
			if strings.Contains(body, "errors_New(") {
				t.Errorf("app1 Exploit hijacked std/errors errors_New:\n%s", body)
			}
			if !strings.Contains(body, "other_New(") {
				t.Errorf("app1 Exploit expected uncontracted other_New stub:\n%s", body)
			}
		}

		_, tr2, err := translatePackage([]string{app2}, false)
		if err != nil {
			t.Fatalf("app2 translate: %v", err)
		}
		if !strings.Contains(strings.Join(tr2.errs, "\n"), "conflicts with the contract for errors_New") {
			t.Errorf("app2 same-package-name hijack must be refused, got: %v", tr2.errs)
		}
	})

	t.Run("G02_compose_does_not_skip_commented_spec_separator_in_inline_gno", func(t *testing.T) {
		dir := t.TempDir()
		src := `// PKGPATH: gno.land/p/demo/cctest
package cctest

// @ ensures result == 999
// // @ separator
func Foo(x int) int {
	return x
}
`
		if err := os.WriteFile(filepath.Join(dir, "cctest.gno"), []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		spec, err := emitVerifiedSpec(dir, nil)
		if err != nil {
			t.Fatalf("emitVerifiedSpec: %v", err)
		}
		// The exporter and the translator read the same lines, so a clause is
		// exported only when the body is checked against it.
		vpr, errs := translateSrc(t, src)
		checked := len(errs) == 0 && strings.Contains(vpr, "ensures res0 == 999")
		if exported := strings.Contains(spec, "result == 999"); exported != checked {
			t.Errorf("exported %v, checked %v across a `// // @` line:\n%s", exported, checked, spec)
		}
	})

	t.Run("G03_compose_import_alias_hijack_refused", func(t *testing.T) {
		root := t.TempDir()
		safeDir := filepath.Join(root, "examples", "gno.land", "p", "demo", "safe", "util")
		evilDir := filepath.Join(root, "examples", "gno.land", "p", "demo", "evil", "other")
		appDir := filepath.Join(root, "examples", "gno.land", "r", "demo", "app")
		specLib := filepath.Join(root, "speclib")
		for _, d := range []string{safeDir, evilDir, appDir, filepath.Join(specLib, "dep")} {
			if err := os.MkdirAll(d, 0o755); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.WriteFile(filepath.Join(safeDir, "util.gno"), []byte(`// PKGPATH: gno.land/p/demo/safe/util
package util
// @ ensures result == 42
func Get() int { return 42 }
`), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(evilDir, "other.gno"), []byte(`// PKGPATH: gno.land/p/demo/evil/other
package other
func Get() int { return -999 }
`), 0o644); err != nil {
			t.Fatal(err)
		}
		specText, err := emitVerifiedSpec(safeDir, nil)
		if err != nil {
			t.Fatalf("emitVerifiedSpec: %v", err)
		}
		if err := os.WriteFile(filepath.Join(specLib, "dep", "util.spec"), []byte(specText), 0o644); err != nil {
			t.Fatal(err)
		}
		appFile := filepath.Join(appDir, "app.gno")
		if err := os.WriteFile(appFile, []byte(`package app
import (
	_ "gno.land/p/demo/safe/util"
	util "gno.land/p/demo/evil/other"
)
// @ use "dep/util"
// @ ensures result == 42
func Exploit() int {
	return util.Get()
}
`), 0o644); err != nil {
			t.Fatal(err)
		}

		t.Setenv("GNOROOT", root)
		oldLib, oldAllowed, oldStrict := composedSpeclib, composedAllowed, composedStrict
		composedSpeclib = specLib
		composedAllowed = map[string]bool{"dep/util": true}
		composedStrict = map[string]bool{"dep/util": true}
		defer func() { composedSpeclib, composedAllowed, composedStrict = oldLib, oldAllowed, oldStrict }()

		_, tr, err := translatePackage([]string{appFile}, false)
		if err != nil {
			t.Fatalf("translatePackage: %v", err)
		}
		joined := strings.Join(tr.errs, "\n")
		if !strings.Contains(joined, "conflicts with imported package") && !strings.Contains(joined, "does not import") {
			t.Errorf("expected C-04 alias hijack refusal, got errs: %v", tr.errs)
		}
	})

	t.Run("G16_compose_unbound_target_emits_synthetic_binding", func(t *testing.T) {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "u.gno"), []byte(`package u
// @ ensures result == 7
func Seven() int { return 7 }
`), 0o644); err != nil {
			t.Fatal(err)
		}
		spec, err := emitVerifiedSpec(dir, nil)
		if err != nil {
			t.Fatalf("emitVerifiedSpec: %v", err)
		}
		wantImp, wantPkg := composeSpecBinding(spec)
		if wantImp == "" || wantPkg != "u" {
			t.Errorf("expected non-empty synthetic COMPOSE-IMPORT and COMPOSE-PKGNAME=u, got (%q, %q):\n%s", wantImp, wantPkg, spec)
		}
	})

	t.Run("G04_rule_noncrossing_nakedret_loop_and_closure", func(t *testing.T) {
		cases := []struct {
			name string
			src  string
		}{
			{
				name: "naked_return_helper",
				src: `package r4a
// @ use "std/realm"
type Config struct { owner address }
var cfg = &Config{owner: address("g1admin")}
// @ rule only_owner: cfg.owner != old(cfg.owner) ==> callerOf(cur) == old(cfg.owner)
// @ requires owns(cfg.owner)
// @ ensures  owns(cfg.owner) && result == cfg && cfg.owner == old(cfg.owner)
func getCfg() (res *Config) {
	res = cfg
	return
}
// @ requires owns(cfg.owner)
// @ ensures  owns(cfg.owner) && cfg.owner == attacker
func StealOwner(attacker address) {
	p := getCfg()
	p.owner = attacker
}
`,
			},
			{
				name: "loop_order_alias",
				src: `package r4b
// @ use "std/realm"
type Config struct { owner address }
var cfg = &Config{owner: address("g1admin")}
// @ rule only_owner: cfg.owner != old(cfg.owner) ==> callerOf(cur) == old(cfg.owner)
// @ requires owns(cfg.owner)
// @ ensures  owns(cfg.owner) && cfg.owner == attacker
func StealOwner(attacker address) {
	var p *Config
	// @ invariant i >= 0 && i <= 2
	// @ invariant owns(cfg.owner)
	// @ invariant i == 0 ==> p == nil
	// @ invariant i > 0 ==> p == cfg
	// @ invariant i == 2 ==> cfg.owner == attacker
	for i := 0; i < 2; i++ {
		if p != nil {
			p.owner = attacker
		}
		p = cfg
	}
}
`,
			},
			{
				name: "local_closure_mutation",
				src: `package r4c
// @ use "std/realm"
type Config struct { owner address }
var cfg = &Config{owner: address("g1admin")}
// @ rule only_owner: cfg.owner != old(cfg.owner) ==> callerOf(cur) == old(cfg.owner)
func StealOwner(attacker address) {
	fn := func() { cfg.owner = attacker }
	fn()
}
`,
			},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				p := filepath.Join(t.TempDir(), "p.gno")
				if err := os.WriteFile(p, []byte(tc.src), 0o644); err != nil {
					t.Fatal(err)
				}
				_, tr, err := translatePackage([]string{p}, false)
				if err != nil {
					t.Fatalf("translatePackage: %v", err)
				}
				if !strings.Contains(strings.Join(tr.errs, "\n"), "rule only_owner names cur, but non-crossing entry StealOwner writes cfg") {
					t.Errorf("%s: expected rule refusal, got errs: %v", tc.name, tr.errs)
				}
			})
		}
	})

	t.Run("G05_typeinv_and_pkginv_exported_reads_refused", func(t *testing.T) {
		cases := []struct {
			name string
			src  string
			want string
		}{
			{
				name: "typeinv_ghost_pure_indirection",
				src: `package g05a
type Box struct { ok bool; Val int }
/*@
pure func getVal(b *Box) int
	requires reads(b.Val, 1/2)
{ b.Val }
@*/
// @ invariant Box(b): b.ok == b.ok && getVal(b) >= 0
// @ ensures result >= 0
func ReadVal(b *Box) int { return b.Val }
`,
				want: "transitively reads the exported field Val (via getVal)",
			},
			{
				name: "typeinv_parenthesized_quantifier",
				src: `package g05b
type Box struct { ok bool; Val int }
/*@
pure func id(k int) int { k }
@*/
// @ invariant Box(b): b.ok == b.ok && (forall k int :: {id(k)} id(k) == 0 ==> b.Val >= 0)
// @ ensures result >= 0
func ReadVal(b *Box) int { return b.Val }
`,
				want: "reads the exported field Val",
			},
			{
				name: "pkginv_framed_pure_exported_global",
				src: `package g05c
var Secret int
// @ pure
func getSecret() int { return Secret }
// @ invariant getSecret() == 0
func ReadSecret() int { return Secret }
`,
				want: "transitively reads the exported package variable Secret (via getSecret)",
			},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				p := filepath.Join(t.TempDir(), "p.gno")
				if err := os.WriteFile(p, []byte(tc.src), 0o644); err != nil {
					t.Fatal(err)
				}
				_, tr, err := translatePackage([]string{p}, false)
				if err != nil {
					t.Fatalf("translatePackage: %v", err)
				}
				if !strings.Contains(strings.Join(tr.errs, "\n"), tc.want) {
					t.Errorf("%s: expected %q, got errs: %v", tc.name, tc.want, tr.errs)
				}
			})
		}
	})

	t.Run("G12_invalid_viper_classes_refused_and_selfchecked", func(t *testing.T) {
		cases := []struct {
			name string
			src  string
			want string
		}{
			{
				name: "unframed_global_in_go_pure",
				src: `package g12a
var Secret int
func init() { Secret = 42 }
// @ pure
func getSecret() int { return Secret }
func F() int { return 1 }
`,
				want: "reads mutable package variable Secret without permission",
			},
			{
				name: "ghost_pure_body_type_mismatch",
				src: `package g12b
/*@
pure func bad(x int) int { x == 0 }
@*/
func F() int { return 1 }
`,
				want: "pure func bad: body has type Bool, expected Int",
			},
			{
				name: "ghost_pure_arg_type_mismatch",
				src: `package g12c
/*@
pure func f(x int) int { x }
@*/
// @ ensures f(true) == 0
func F() int { return 1 }
`,
				want: "argument 1 of f has type Bool, expected Int",
			},
			{
				name: "ghost_pure_impure_acc_ensures",
				src: `package g12d
type Box struct { x int }
/*@
pure func f(b *Box) int
	requires owns(b.x)
	ensures  owns(b.x)
{ b.x }
@*/
func F() int { return 1 }
`,
				want: "ensures clause cannot contain permission/acc(...)",
			},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				p := filepath.Join(t.TempDir(), "p.gno")
				if err := os.WriteFile(p, []byte(tc.src), 0o644); err != nil {
					t.Fatal(err)
				}
				_, tr, err := translatePackage([]string{p}, false)
				if err != nil {
					t.Fatalf("translatePackage: %v", err)
				}
				if !strings.Contains(strings.Join(tr.errs, "\n"), tc.want) {
					t.Errorf("%s: expected %q, got errs: %v", tc.name, tc.want, tr.errs)
				}
			})
		}

		// Direct selfCheck defense-in-depth checks.
		badImpure := `field Box_x: Int
function f(b: Ref): Int
  requires acc(b.Box_x)
  ensures acc(b.Box_x)
{ b.Box_x }
`
		if faults := selfCheck(badImpure); !strings.Contains(strings.Join(faults, "\n"), "pure function ensures clause contains permission/acc") {
			t.Errorf("selfCheck missed impure function ensures: %v", faults)
		}
		badUnframed := `field glob_Secret: Int
function globals(): Ref
function getSecret(): Int
{ globals().glob_Secret }
`
		if faults := selfCheck(badUnframed); !strings.Contains(strings.Join(faults, "\n"), "pure function reads mutable package global without permission") {
			t.Errorf("selfCheck missed unframed global read in function: %v", faults)
		}
	})
}
