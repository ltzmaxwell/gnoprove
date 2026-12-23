package main

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

// TestRealmContextSpecModel pins T199. RED: a clause calling
// unsafe.CurrentRealm() is refused for having no pure contract. Fixed: the
// pure spec-model functions read the same frame expressions the body does.
func TestRealmContextSpecModel(t *testing.T) {
	_, bad := realmRun(t, "t199-realmctx-bad", "v.gno")
	if got := strings.Join(bad.errs, "\n"); !strings.Contains(got, "`unsafe.CurrentRealm` has no pure contract") {
		t.Errorf("the unsafe builtin is callable from a spec: %v", bad.errs)
	}

	vpr, tr := realmRun(t, "t199-realmctx", "v.gno")
	if len(tr.errs) > 0 {
		t.Fatalf("refused: %v", tr.errs)
	}
	for _, want := range []string{
		`requires frameIsCode\(frameCurrent\(top\)\) == \(frameRealmPath\(frameCurrent\(top\)\) != Seq\[Int\]\(\)\)`,
		`assert frameCurrent\(top\d*\) == r`,
		`assert framePrev\(top\d*\) == p`,
		`assert frameRealmAddr\(frameOrigin\(top\d*\)\) == a`,
	} {
		if !regexp.MustCompile(want).MatchString(vpr) {
			t.Errorf("missing %q:\n%s", want, vpr)
		}
	}
	if strings.Contains(vpr, "function currentRealm") {
		t.Errorf("the model function is an uninterpreted Viper function, not the frame read:\n%s", vpr)
	}

	_, pure := realmRun(t, "t199-realmctx-pure", "v.gno")
	if got := strings.Join(pure.errs, "\n"); !strings.Contains(got, "`currentRealm()` reads the caller's frame") {
		t.Errorf("a pure function names a frame it does not have: %v", pure.errs)
	}
}

// TestRealmContextShadowed pins the fix round: a bound name -- a package
// variable, a parameter, or a user pure function -- is the author's binding,
// never the frame model (which would verify a claim false on the VM).
func TestRealmContextShadowed(t *testing.T) {
	for _, d := range []string{"t199-shadow-global", "t199-shadow-param"} {
		_, tr := realmRun(t, d, "v.gno")
		if got := strings.Join(tr.errs, "\n"); !strings.Contains(got, "shadows the realm-context builtin") {
			t.Errorf("%s: a shadowing binding was not resolved to the user's value: %v", d, tr.errs)
		}
	}

	vpr, tr := realmRun(t, "t199-shadow-pure", "v.gno")
	if len(tr.errs) > 0 {
		t.Fatalf("refused: %v", tr.errs)
	}
	if strings.Contains(vpr, "assert frameRealmAddr(frameOrigin(") {
		t.Errorf("a user originCaller was rewritten to the frame model:\n%s", vpr)
	}
	for _, want := range []string{
		`function originCaller\(\): Seq\[Int\]\n\{ Seq\[Int\]\(\) \}`,
		`assert originCaller\(\) == a`,
	} {
		if !regexp.MustCompile(want).MatchString(vpr) {
			t.Errorf("missing %q:\n%s", want, vpr)
		}
	}
}

// TestRealmContextTranslatorBindings pins fix 2: the bindings the translator
// itself introduces -- a type-switch name, a lifted capture -- and a verbatim
// raw declaration are the author's, never the realm-context frame model.
func TestRealmContextTranslatorBindings(t *testing.T) {
	for _, d := range []string{"t199-shadow-switch", "t199-shadow-capture"} {
		vpr, tr := realmRun(t, d, "v.gno")
		if got := strings.Join(tr.errs, "\n"); !strings.Contains(got, "shadows the realm-context builtin") {
			t.Errorf("%s: a translator-introduced binding was read as the frame model: %v", d, tr.errs)
		}
		if strings.Contains(vpr, "assert frameRealmAddr(frameOrigin(") || strings.Contains(vpr, "assert frameCurrent(") {
			t.Errorf("%s: the model word was expanded over a bound name:\n%s", d, vpr)
		}
	}
	for _, d := range []string{"t199-switch-control", "t199-capture-control"} {
		vpr, tr := realmRun(t, d, "v.gno")
		if got := strings.Join(tr.errs, "\n"); !strings.Contains(got, "g is also a variable of this function") {
			t.Errorf("%s: want the call to a local function refused, got %v", d, tr.errs)
		}
		if strings.Contains(vpr, "assert frameRealmAddr(frameOrigin(") || strings.Contains(vpr, "assert frameCurrent(") {
			t.Errorf("%s: g was read as the frame model:\n%s", d, vpr)
		}
	}

	vpr, tr := realmRun(t, "t199-shadow-raw", "v.gno")
	if len(tr.errs) > 0 {
		t.Fatalf("raw function refused: %v", tr.errs)
	}
	if strings.Contains(vpr, "assert frameRealmAddr(frameOrigin(") {
		t.Errorf("a raw originCaller was rewritten to the frame model:\n%s", vpr)
	}
	for _, want := range []string{
		`function originCaller\(\): Seq\[Int\] \{ Seq\[Int\]\(\) \}`,
		`assert originCaller\(\) == a`,
	} {
		if !regexp.MustCompile(want).MatchString(vpr) {
			t.Errorf("raw function: missing %q:\n%s", want, vpr)
		}
	}

	vpr, tr = realmRun(t, "t199-shadow-raw-pred", "v.gno")
	if len(tr.errs) > 0 {
		t.Fatalf("raw predicate refused: %v", tr.errs)
	}
	if strings.Contains(vpr, "assert frameRealmAddr(frameOrigin(") {
		t.Errorf("a raw predicate originCaller was rewritten to the frame model:\n%s", vpr)
	}
	for _, want := range []string{
		`predicate originCaller\(\)`,
		`assert originCaller\(\)`,
	} {
		if !regexp.MustCompile(want).MatchString(vpr) {
			t.Errorf("raw predicate: missing %q:\n%s", want, vpr)
		}
	}
}

// TestRealmContextDomainAndSpecCapture pins fix 4: a function declared inside a
// verbatim domain is the author's, and an enclosing name a lifted literal's
// spec alone mentions must not be read as the frame model.
func TestRealmContextDomainAndSpecCapture(t *testing.T) {
	for _, d := range []string{"t199-shadow-domain", "t199-shadow-domain-verbatim"} {
		vpr, tr := realmRun(t, d, "v.gno")
		if len(tr.errs) > 0 {
			t.Fatalf("%s: refused: %v", d, tr.errs)
		}
		if strings.Contains(vpr, "assert frameRealmAddr(frameOrigin(") {
			t.Errorf("%s: a domain function was rewritten to the frame model:\n%s", d, vpr)
		}
		if !strings.Contains(vpr, "assert originCaller() == a") {
			t.Errorf("%s: the assert did not resolve to the domain function:\n%s", d, vpr)
		}
	}

	vpr, tr := realmRun(t, "t199-shadow-spec-capture", "v.gno")
	if got := strings.Join(tr.errs, "\n"); !strings.Contains(got, "shadows the realm-context builtin") {
		t.Errorf("a spec-only enclosing binding was read as the frame model: %v", tr.errs)
	}
	if strings.Contains(vpr, "assert frameRealmAddr(frameOrigin(") {
		t.Errorf("the model word was expanded over a spec-only binding:\n%s", vpr)
	}

	vpr, tr = realmRun(t, "t199-spec-capture-control", "v.gno")
	if got := strings.Join(tr.errs, "\n"); !strings.Contains(got, "cannot tell what type myOrigin() == myOrigin() compares") {
		t.Errorf("control: want the unknown call refused, got %v", tr.errs)
	}
	if strings.Contains(vpr, "assert frameRealmAddr(frameOrigin(") {
		t.Errorf("control: the spec-only name was read as the frame model:\n%s", vpr)
	}
}

// TestRealmContextBoxedAndVerbatim pins fix 3: a heap-celled local, a raw
// block whose comment holds a brace, and a non-raw verbatim function are the
// author's, never the frame model.
func TestRealmContextBoxedAndVerbatim(t *testing.T) {
	for _, d := range []string{"t199-shadow-boxed", "t199-shadow-boxed-closure"} {
		vpr, tr := realmRun(t, d, "v.gno")
		if got := strings.Join(tr.errs, "\n"); !strings.Contains(got, "shadows the realm-context builtin") {
			t.Errorf("%s: a boxed local was read as the frame model: %v", d, tr.errs)
		}
		if strings.Contains(vpr, "assert frameRealmAddr(frameOrigin(") || strings.Contains(vpr, "assert frameCurrent(") {
			t.Errorf("%s: the model word was expanded over a celled local:\n%s", d, vpr)
		}
	}

	for _, d := range []string{"t199-shadow-raw-comment", "t199-shadow-verbatim"} {
		vpr, tr := realmRun(t, d, "v.gno")
		if len(tr.errs) > 0 {
			t.Fatalf("%s: refused: %v", d, tr.errs)
		}
		if strings.Contains(vpr, "assert frameRealmAddr(frameOrigin(") {
			t.Errorf("%s: a declared originCaller was rewritten to the frame model:\n%s", d, vpr)
		}
		for _, want := range []string{
			`function originCaller\(\): Seq\[Int\] \{ Seq\[Int\]\(\) \}`,
			`assert originCaller\(\) == a`,
		} {
			if !regexp.MustCompile(want).MatchString(vpr) {
				t.Errorf("%s: missing %q:\n%s", d, want, vpr)
			}
		}
	}
}

// TestRealmContextLoopAndContractNames pins fix 6: a loop-init local and a
// contract's bare name are bindings, and a `function` inside a mixed block or
// a mid-line block is a declaration, never the realm-context frame model.
func TestRealmContextLoopAndContractNames(t *testing.T) {
	for _, d := range []struct{ dir, want string }{
		{"t199-shadow-loopinit", "shadows the realm-context builtin"},
		{"t199-shadow-contract-name", "names a contract, not a function"},
	} {
		_, tr := realmRun(t, d.dir, "v.gno")
		if got := strings.Join(tr.errs, "\n"); !strings.Contains(got, d.want) {
			t.Errorf("%s: the model word was not refused: %v", d.dir, tr.errs)
		}
	}

	for _, d := range []string{
		"t199-shadow-mixed-pred", "t199-shadow-mixed-pure",
		"t199-shadow-mixed-contract", "t199-shadow-midline",
	} {
		vpr, tr := realmRun(t, d, "v.gno")
		if len(tr.errs) > 0 {
			t.Fatalf("%s: refused: %v", d, tr.errs)
		}
		if strings.Contains(vpr, "assert frameRealmAddr(frameOrigin(") {
			t.Errorf("%s: the model word expanded over a declaration:\n%s", d, vpr)
		}
		want := `function originCaller\(\): Seq\[Int\]`
		if !regexp.MustCompile(want).MatchString(vpr) {
			t.Errorf("%s: the block's function was dropped:\n%s", d, vpr)
		}
		if !strings.Contains(vpr, "assert originCaller() == a") {
			t.Errorf("%s: the assert does not name the declared originCaller:\n%s", d, vpr)
		}
	}
}

// TestRealmContextWhitespaceAndDroppedBlocks pins fix 5: Viper is
// whitespace-insensitive, so a declaration whose name starts on the next line
// still registers, and a block whose delimiter line carries content is emitted
// and registered, never silently dropped.
func TestRealmContextWhitespaceAndDroppedBlocks(t *testing.T) {
	for _, d := range []string{
		"t199-shadow-raw-nameline", "t199-shadow-nameline",
		"t199-shadow-raw-domain-nameline", "t199-shadow-domain-nameline",
		"t199-shadow-raw-content", "t199-shadow-content",
	} {
		vpr, tr := realmRun(t, d, "v.gno")
		if len(tr.errs) > 0 {
			t.Fatalf("%s: refused: %v", d, tr.errs)
		}
		if strings.Contains(vpr, "assert frameRealmAddr(frameOrigin(") {
			t.Errorf("%s: the model word expanded over a declared originCaller:\n%s", d, vpr)
		}
		want := []string{
			`originCaller\(\): Seq\[Int\]`,
			`assert originCaller\(\) == a`,
		}
		if strings.Contains(d, "domain") || strings.Contains(d, "content") {
			want = append(want, `axiom empty`)
		}
		for _, want := range want {
			if !regexp.MustCompile(want).MatchString(vpr) {
				t.Errorf("%s: missing %q (block dropped or not registered):\n%s", d, want, vpr)
			}
		}
	}

	_, tr := realmRun(t, "t199-broken-block", "v.gno")
	if got := strings.Join(tr.errs, "\n"); !strings.Contains(got, "not closed with `@*/`") {
		t.Errorf("a block closed with `*/` was not refused: %v", tr.errs)
	}
}

// TestRealmContextCloseLexer pins fix 10: the block closes at the lexer's
// first `*/`, so an earlier plain `*/` refuses instead of folding a later
// `@*/` over it and silently dropping the declaration.
func TestRealmContextCloseLexer(t *testing.T) {
	for _, d := range []string{
		"t199-shadow-f10-multiline", "t199-shadow-f10-singleline", "t199-shadow-f10-control",
	} {
		_, tr := realmRun(t, d, "v.gno")
		if got := strings.Join(tr.errs, "\n"); !strings.Contains(got, "not closed with `@*/`") {
			t.Errorf("%s: a plain `*/` was not refused: %v", d, tr.errs)
		}
	}
}

// TestRealmContextLexer pins fix 7 and fix 9: one Viper-aware lexer handles a
// TAB after `function`, a brace inside a string, and a block comment that
// hides a real block -- while a comment or string that only looks like one is
// not a block, and a stale state never eats the next real one.
func TestRealmContextLexer(t *testing.T) {
	for _, d := range []string{
		"t199-shadow-head-tab", "t199-shadow-string-brace",
		"t199-shadow-blockcomment", "t199-shadow-blockcomment-apos",
		"t199-shadow-blockcomment-crossline", "t199-shadow-blockcomment-apos-crossline",
		"t199-shadow-rawstring-crossline", "t199-shadow-stale-blockcomment",
	} {
		vpr, tr := realmRun(t, d, "v.gno")
		if len(tr.errs) > 0 {
			t.Fatalf("%s: refused: %v", d, tr.errs)
		}
		if strings.Contains(vpr, "assert frameRealmAddr(frameOrigin(") {
			t.Errorf("%s: the model word expanded over a declaration:\n%s", d, vpr)
		}
		if !regexp.MustCompile(`function\s+originCaller\(\): Seq\[Int\]`).MatchString(vpr) {
			t.Errorf("%s: the block's function was dropped:\n%s", d, vpr)
		}
		if !strings.Contains(vpr, "assert originCaller() == a") {
			t.Errorf("%s: the assert does not name the declared originCaller:\n%s", d, vpr)
		}
	}

	vpr, tr := realmRun(t, "t199-shadow-lookalike", "v.gno")
	if len(tr.errs) > 0 {
		t.Fatalf("lookalike refused: %v", tr.errs)
	}
	if !regexp.MustCompile(`assert frameRealmAddr\(frameOrigin\(`).MatchString(vpr) {
		t.Errorf("a lookalike was parsed as a ghost block:\n%s", vpr)
	}
	vpr, tr = realmRun(t, "t199-shadow-rawstring-block", "v.gno")
	if len(tr.errs) > 0 {
		t.Fatalf("raw string block refused: %v", tr.errs)
	}
	if !regexp.MustCompile(`assert frameRealmAddr\(frameOrigin\(`).MatchString(vpr) {
		t.Errorf("a block in a raw string was parsed as a ghost block:\n%s", vpr)
	}
	if regexp.MustCompile(`function\s+originCaller`).MatchString(vpr) {
		t.Errorf("a block in a raw string emitted a declaration:\n%s", vpr)
	}
}

// TestGhostLexer pins the shared lexer's grammar: braces and openers in
// comments and literals are not code, and a block comment or raw string spans
// its line.
func TestGhostLexer(t *testing.T) {
	st := &lexState{}
	if got := braceDelta(lexLine(`ensures s == "{" || s == "x"`, st)); got != 0 {
		t.Errorf("a string brace counted: %d", got)
	}
	if got := braceDelta(lexLine(`domain D { axiom a { x } } // {`, st)); got != 0 {
		t.Errorf("a comment brace counted: %d", got)
	}
	if at := midLineGhost("var pad = 0 /* see http://x */ /*@raw function f()", &lexState{}); at < 0 {
		t.Error("a block comment hid a real block")
	}
	if at := midLineGhost("var pad = 0 /* it's a pad */ /*@raw function f()", &lexState{}); at < 0 {
		t.Error("a quote in a block comment hid a real block")
	}
	for _, tc := range []struct{ first, next string }{
		{"var pad = 0 /* starts here", "see http://x */ /*@raw function f()"},
		{"var pad = 0 /* starts here", "it's a pad */ /*@raw function f()"},
		{"var raw = `multi", "line` /*@raw function f()"},
	} {
		st := &lexState{}
		if at := midLineGhost(tc.first, st); at >= 0 {
			t.Errorf("%q: a block was found inside an open comment or literal: %d", tc.first, at)
		}
		if at := midLineGhost(tc.next, st); at < 0 {
			t.Errorf("%q after %q: a cross-line comment hid a real block", tc.next, tc.first)
		}
	}
	for _, bad := range []string{
		`var s = "/*@raw function f()"`, `// /*@raw function f()`,
		`var x = 1 /* /*@raw function f() */`,
	} {
		if at := midLineGhost(bad, &lexState{}); at >= 0 {
			t.Errorf("%q: %d is not a block", bad, at)
		}
	}
}

// reexamRealm writes one realm file into a fresh dir and translates it.
func reexamRealm(t *testing.T, src string) (string, *translator) {
	t.Helper()
	dir := t.TempDir()
	p := dir + "/v.gno"
	if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := loadRealms(dir); err != nil {
		t.Fatal(err)
	}
	vpr, tr, err := translatePackage([]string{p}, false)
	if err != nil {
		t.Fatal(err)
	}
	return vpr, tr
}

// TestReexamT199Shapes: bindings and declarations the fix rounds did not name.
func TestReexamT199Shapes(t *testing.T) {
	hdr := func(n string) string {
		return "// PKGPATH: gno.land/r/gnoprove/realms/rx" + n + "\npackage rx" + n +
			"\n\nimport \"chain/runtime/unsafe\"\n\n// @ use \"std/realm\"\n\n"
	}
	cases := []struct{ name, body string }{
		{"namedres", `func Check(cur realm) (currentRealm func() realm) {
	cross(cur)
	r := unsafe.CurrentRealm()
	// @ assert currentRealm() == r
	_ = r
	return nil
}
`},
		{"recv", `type T struct{}

func (currentRealm T) Check(cur realm) {
	cross(cur)
	r := unsafe.CurrentRealm()
	// @ assert currentRealm() == r
	_ = r
}
`},
		{"ifinit", `func g() realm { return unsafe.PreviousRealm() }

func Check(cur realm) {
	cross(cur)
	r := unsafe.CurrentRealm()
	if currentRealm := g; true {
		// @ assert currentRealm() == r
		_ = currentRealm
	}
	_ = r
}
`},
		{"switchinit", `func g() realm { return unsafe.PreviousRealm() }

func Check(cur realm, n int) {
	cross(cur)
	r := unsafe.CurrentRealm()
	switch currentRealm := g; n {
	case 1:
		// @ assert currentRealm() == r
		_ = currentRealm
	}
	_ = r
}
`},
		{"varblock", `func g() realm { return unsafe.PreviousRealm() }

func Check(cur realm) {
	cross(cur)
	r := unsafe.CurrentRealm()
	var currentRealm = g
	// @ assert currentRealm() == r
	_ = currentRealm
	_ = r
}
`},
		{"litparam", `func Check(cur realm) {
	cross(cur)
	f := func(currentRealm func() realm) {
		r := unsafe.CurrentRealm()
		// @ assert currentRealm() == r
		_ = r
	}
	_ = f
}
`},
		{"ghostpuretop", `/*@
pure func me(top int) realm { currentRealm() }
@*/

func Check(cur realm) {
	cross(cur)
	r := unsafe.CurrentRealm()
	// @ assert me(0) == r
	_ = r
}
`},
		{"ghostpredtop", `/*@
predicate P(top int) { currentRealm() == currentRealm() }
@*/

func Check(cur realm) {
	cross(cur)
}
`},
		{"ghostassume", `/*@
assume pure func me() realm
  ensures result == currentRealm()
@*/

func Check(cur realm) {
	cross(cur)
	r := unsafe.CurrentRealm()
	// @ assert me() == r
	_ = r
}
`},
		{"stubshadow", `// @ ensures currentRealm() == previousRealm()
func F(currentRealm func() realm) {
}

func G(cur realm) {
	cross(cur)
	F(nil)
	r := unsafe.CurrentRealm()
	p := unsafe.PreviousRealm()
	// @ assert r == p
}
`},
		{"crossreq", `// @ requires currentRealm() == previousRealm()
func Check(cur realm) {
	cross(cur)
}
`},
		{"crossens", `// @ ensures originCaller() == originCaller()
func Check(cur realm) {
	cross(cur)
}
`},
		{"precross", `func Check(cur realm) {
	// @ assert currentRealm() == currentRealm()
	cross(cur)
}
`},
		{"litspec", `func Check(cur realm) {
	cross(cur)
	f := func() {
		r := unsafe.CurrentRealm()
		// @ assert currentRealm() == r
		_ = r
	}
	f()
}
`},
		{"contract", `/*@
contract C(x int)
  requires previousRealm() == currentRealm()
@*/

func Check(cur realm) {
	cross(cur)
}
`},
	}
	for _, c := range cases {
		vpr, tr := reexamRealm(t, hdr(c.name)+c.body)
		t.Logf("%s errs=%v selfcheck=%v", c.name, tr.errs, selfCheck(vpr))
		errs := strings.Join(tr.errs, "\n")
		switch c.name {
		case "precross":
			if errs != "" || !strings.Contains(vpr, "assert frameCurrent(top) == frameCurrent(top)") {
				t.Errorf("%s: want the frame read, got %v", c.name, tr.errs)
			}
		case "litspec":
			if errs != "" || !strings.Contains(vpr, "r := frameCurrent(top1)\n  assert frameCurrent(top1) == r") {
				t.Errorf("%s: spec and body disagree in the literal: %v", c.name, tr.errs)
			}
		default:
			if !strings.Contains(errs, "shadows the realm-context builtin") && !strings.Contains(errs, "takes no ghost top") {
				t.Errorf("%s: a realm word over a binding or without a top was not refused: %v", c.name, tr.errs)
			}
			if regexp.MustCompile(`assert (currentRealm\(\)|frameCurrent\(top\d*\)) == r`).MatchString(vpr) {
				t.Errorf("%s: the assert was emitted over a refused word", c.name)
			}
		}
		if c.name == "stubshadow" {
			if i := strings.Index(vpr, "method F"); i >= 0 {
				t.Logf("STUB VPR:\n%s", vpr[max(0, i-100):])
			}
		}
		if c.name == "crossreq" {
			if i := strings.Index(vpr, "requires frameCurrent(top)"); i >= 0 {
				t.Logf("%s CTX:\n%s", c.name, vpr[max(0, i-400):min(len(vpr), i+300)])
			}
		}
		if c.name == "precross" || c.name == "litspec" {
			if i := strings.Index(vpr, "method Check"); i >= 0 {
				t.Logf("%s METHOD:\n%s", c.name, vpr[i:])
			}
			if i := strings.Index(vpr, "method lit"); i >= 0 {
				t.Logf("%s LIT:\n%s", c.name, vpr[i:min(len(vpr), i+900)])
			}
		}
		for _, l := range strings.Split(vpr, "\n") {
			if strings.Contains(l, "frameCurrent(") || strings.Contains(l, "framePrev(") ||
				strings.Contains(l, "function me") || strings.Contains(l, "predicate P") ||
				strings.Contains(l, "currentRealm") {
				t.Logf("%s   | %s", c.name, l)
			}
		}
	}
}
