package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// realmDirs are the -realms fixtures with a golden per realm.
var realmDirs = []string{"c108-import-write", "c108-import-write_ok", "c108-writekind", "c107c-launder-direct", "c107c-launder-recv", "c107c-launder_ok", "c107c-libresult_ok", "c107c-readonly_ok", "c110e-param", "c110e-shadow", "c110d-pheld", "c110d-litparam", "c110d-xpheld", "c110c-ptrapp", "c110c-sliceapp", "c110c-rangev", "c110c-xapp", "c110c-xappv", "c110b-valstruct", "c110b-valstruct_ann", "c110b-arrval", "c110b-exposure", "c110-litcap", "c110-litstore", "c110-pkglit", "c110-litfield", "c110-fvstore", "c110-mvstore", "chal-getter", "chal-getter_ann", "chal-getter_bad", "chal-getter_fv", "chal-getter_fv_bad", "chal104f-poslit", "chal104f-methvalcall", "chal104f-methvalarg", "chal104f-ifacenode", "chal104f-ifacelib", "chal104f-directnode", "chal104e-multiarg", "chal104e-variadic", "chal104e-itercb", "chal104e-mapkey", "chal104e-mapidx", "chal104e-iface", "chal104e-getstored", "chal104d-unary", "chal104d-cmp", "chal104d-svlit", "chal104d-arrlit", "chal104c-localfn", "chal104c-namedres", "chal104c-typeswitch", "chal104c-embed", "chal104c-fieldref", "chal104c-pkgiife", "chal104c-strictcb", "chal104c-fieldref_ok", "c104d-libfill", "c104c-ptrstore", "c104c-recvstore", "c104b-callinit", "c104b-closure", "c104b-cond", "c104b-idfn", "c104b-keepfield", "c104b-localslice", "c104b-localstore", "c104b-localstruct", "c104b-mapconst", "c104b-methval", "c104b-multi", "c104b-ownmethod", "c104b-paramset", "c104b-slice", "c104b-structval", "c104b-twotrees", "chal-initesc", "chal-initesc-fn", "chal-initesc_ok", "chal-owntype", "chal-pager", "chal-star", "chal104-alias", "chal104-anyfield", "chal104-libstore", "chal104-methval", "handout", "handout_bad", "handout_ok", "handout_store", "handout_subslice", "owned", "rely_bad", "stamp", "third", "third_ok", "tinv_ew", "c120-ok", "c120-stale", "c120-sub", "c120-closure", "c120-println", "c120-thread", "c120-thread_bad", "c120-println2", "c120-iscurrent", "c124-send", "c124-send_bad", "c124-previous", "c124-issue", "c124-issue_bad", "c124-readonly", "c124-denom_bad", "t199-realmctx", "t199-shadow-global", "t199-shadow-param", "t199-shadow-pure", "t199-shadow-switch", "t199-shadow-capture", "t199-switch-control", "t199-capture-control", "t199-shadow-raw", "t199-shadow-raw-pred", "t199-shadow-boxed", "t199-shadow-boxed-closure", "t199-shadow-raw-comment", "t199-shadow-verbatim", "t199-shadow-domain", "t199-shadow-domain-verbatim", "t199-shadow-spec-capture", "t199-spec-capture-control", "t199-shadow-raw-nameline", "t199-shadow-nameline", "t199-shadow-raw-domain-nameline", "t199-shadow-domain-nameline", "t199-shadow-raw-content", "t199-shadow-content", "t199-broken-block", "t199-shadow-loopinit", "t199-shadow-mixed-pred", "t199-shadow-mixed-pure", "t199-shadow-mixed-contract", "t199-shadow-midline", "t199-shadow-contract-name", "t199-shadow-head-tab", "t199-shadow-string-brace", "t199-shadow-blockcomment", "t199-shadow-blockcomment-apos", "t199-shadow-blockcomment-crossline", "t199-shadow-blockcomment-apos-crossline", "t199-shadow-rawstring-crossline", "t199-shadow-stale-blockcomment", "t199-shadow-rawstring-block", "t199-shadow-lookalike", "t199-shadow-f10-multiline", "t199-shadow-f10-singleline", "t199-shadow-f10-control", "t234a-iscurrent"}

// refusedRealms are the fixture files refused, with a piece of the message.
var refusedRealms = map[string]string{
	"testdata/realms/chal-pager/a.gno":                "may write what receiver returns to it",
	"testdata/realms/t199-switch-control/v.gno":       "g is also a variable of this function",
	"testdata/realms/t199-capture-control/v.gno":      "g is also a variable of this function",
	"testdata/realms/t199-spec-capture-control/v.gno": "myOrigin is also a variable of this function",
	"testdata/realms/t234a-iscurrent/a.gno":           "IsCurrent in a crossing function's contract",
	"testdata/realms/chal104f-poslit/v.gno":           "names tree",
	"testdata/realms/chal104f-methvalcall/v.gno":      "names tree",
	"testdata/realms/chal104f-methvalarg/v.gno":       "names tree",
	"testdata/realms/chal104f-ifacenode/v.gno":        "names tree",
	"testdata/realms/chal104f-ifacelib/v.gno":         "names tree",
	"testdata/realms/chal104f-directnode/v.gno":       "names tree",
	// Set on a tree another realm owns, whose nodes this run cannot read.
	"testdata/realms/chal104e-multiarg/a.gno":   "may write receiver.node.leftNode, which may be another realm's object",
	"testdata/realms/chal104e-variadic/a.gno":   "may write receiver.node.leftNode, which may be another realm's object",
	"testdata/realms/chal104e-itercb/a.gno":     "may write receiver.node.leftNode, which may be another realm's object",
	"testdata/realms/chal104e-mapkey/a.gno":     "may write receiver.node.leftNode, which may be another realm's object",
	"testdata/realms/chal104e-mapidx/a.gno":     "may write receiver.node.leftNode, which may be another realm's object",
	"testdata/realms/chal104e-iface/a.gno":      "may write receiver.node.leftNode, which may be another realm's object",
	"testdata/realms/chal104e-getstored/a.gno":  "may write receiver.node.leftNode, which may be another realm's object",
	"testdata/realms/chal104d-unary/a.gno":      "may write receiver.node.leftNode, which may be another realm's object",
	"testdata/realms/chal104d-cmp/a.gno":        "may write receiver.node.leftNode, which may be another realm's object",
	"testdata/realms/chal104d-svlit/a.gno":      "may write receiver.node.leftNode, which may be another realm's object",
	"testdata/realms/chal104d-arrlit/a.gno":     "may write receiver.node.leftNode, which may be another realm's object",
	"testdata/realms/c104b-callinit/a.gno":      "may write receiver.node.leftNode, which may be another realm's object",
	"testdata/realms/c104b-idfn/a.gno":          "may write receiver.node.leftNode, which may be another realm's object",
	"testdata/realms/c104b-localslice/a.gno":    "may write receiver.node.leftNode, which may be another realm's object",
	"testdata/realms/c104b-localstruct/a.gno":   "may write receiver.node.leftNode, which may be another realm's object",
	"testdata/realms/c104b-mapconst/a.gno":      "may write receiver.node.leftNode, which may be another realm's object",
	"testdata/realms/c104b-multi/a.gno":         "may write receiver.node.leftNode, which may be another realm's object",
	"testdata/realms/c104b-ownmethod/a.gno":     "may write receiver.node.leftNode, which may be another realm's object",
	"testdata/realms/c104b-paramset/a.gno":      "may write receiver.node.leftNode, which may be another realm's object",
	"testdata/realms/chal104-alias/a.gno":       "may write receiver.node.leftNode, which may be another realm's object",
	"testdata/realms/chal104-anyfield/a.gno":    "may write receiver.node.leftNode, which may be another realm's object",
	"testdata/realms/handout/a.gno":             "may write receiver.node.leftNode, which may be another realm's object",
	"testdata/realms/chal104e-multiarg/v.gno":   "names tree",
	"testdata/realms/chal104e-variadic/v.gno":   "names tree",
	"testdata/realms/chal104e-itercb/v.gno":     "names tree",
	"testdata/realms/chal104e-mapkey/v.gno":     "names tree",
	"testdata/realms/chal104e-mapidx/v.gno":     "names tree",
	"testdata/realms/chal104e-iface/v.gno":      "names tree",
	"testdata/realms/chal104e-getstored/v.gno":  "names tree",
	"testdata/realms/chal104d-unary/v.gno":      "names tree",
	"testdata/realms/chal104d-cmp/v.gno":        "names tree",
	"testdata/realms/chal104d-svlit/v.gno":      "names tree",
	"testdata/realms/chal104d-arrlit/v.gno":     "names tree",
	"testdata/realms/chal104c-localfn/v.gno":    "names tree",
	"testdata/realms/chal104c-namedres/v.gno":   "names tree",
	"testdata/realms/chal104c-typeswitch/v.gno": "names tree",
	"testdata/realms/chal104c-embed/v.gno":      "names tree",
	"testdata/realms/chal104c-fieldref/v.gno":   "names tree",
	"testdata/realms/chal104c-pkgiife/v.gno":    "names tree",
	"testdata/realms/chal104c-strictcb/v.gno":   "names tree",
	"testdata/realms/c104d-libfill/v.gno":       "names tree",
	"testdata/realms/c104c-ptrstore/v.gno":      "names tree",
	"testdata/realms/c104c-recvstore/v.gno":     "outside any required acc",
	"testdata/realms/c104b-callinit/v.gno":      "names tree",
	"testdata/realms/c104b-closure/v.gno":       "names tree",
	"testdata/realms/c104b-cond/v.gno":          "names tree",
	"testdata/realms/c104b-idfn/v.gno":          "names tree",
	"testdata/realms/c104b-keepfield/v.gno":     "names tree",
	"testdata/realms/c104b-localslice/v.gno":    "names tree",
	"testdata/realms/c104b-localstore/v.gno":    "names tree",
	"testdata/realms/c104b-localstruct/v.gno":   "names tree",
	"testdata/realms/c104b-mapconst/v.gno":      "names tree",
	"testdata/realms/c104b-multi/v.gno":         "names tree",
	"testdata/realms/c104b-ownmethod/v.gno":     "names tree",
	"testdata/realms/c104b-paramset/v.gno":      "names tree",
	"testdata/realms/c104b-slice/v.gno":         "names tree",
	"testdata/realms/c104b-structval/v.gno":     "names tree",
	"testdata/realms/chal104-alias/v.gno":       "names tree",
	"testdata/realms/chal104-anyfield/v.gno":    "names tree",
	"testdata/realms/handout/v.gno":             "names tree",
	"testdata/realms/handout_store/v.gno":       "names box",
	"testdata/realms/tinv_ew/v.gno":             "names r.Tree",
	"testdata/realms/c110b-exposure/v.gno":      "names tree",
	"testdata/realms/c110c-xapp/v.gno":          "names tree",
	"testdata/realms/c110c-xappv/v.gno":         "names tree",
	"testdata/realms/c110d-xpheld/v.gno":        "names tree",
	// T199 F1: a shadowing binding must win over the realm-context model word.
	"testdata/realms/t199-shadow-global/v.gno":  "shadows the realm-context builtin",
	"testdata/realms/t199-shadow-param/v.gno":   "shadows the realm-context builtin",
	"testdata/realms/t199-shadow-switch/v.gno":  "shadows the realm-context builtin",
	"testdata/realms/t199-shadow-capture/v.gno": "shadows the realm-context builtin",
	// T199 fix 3a: a heap-celled local is the author's binding.
	"testdata/realms/t199-shadow-boxed/v.gno":         "shadows the realm-context builtin",
	"testdata/realms/t199-shadow-boxed-closure/v.gno": "shadows the realm-context builtin",
	// T199 fix 4b: a name only a lifted literal's spec mentions is still the
	// enclosing function's binding.
	"testdata/realms/t199-shadow-spec-capture/v.gno": "shadows the realm-context builtin",
	// T199 fix 5: a ghost block closed with `*/` instead of `@*/` is refused.
	"testdata/realms/t199-broken-block/v.gno": "not closed with `@*/`",
	// T199 fix 6: a loop-init local, a mixed block's verbatim function, a
	// mid-line block and a contract's bare name are never the frame model.
	"testdata/realms/t199-shadow-loopinit/v.gno":      "shadows the realm-context builtin",
	"testdata/realms/t199-shadow-contract-name/v.gno": "names a contract, not a function",
	// T199 fix 10: the block closes at the lexer's first `*/`, so a later
	// `@*/` on the line is refused instead of folded over it and dropped.
	"testdata/realms/t199-shadow-f10-multiline/v.gno":  "not closed with `@*/`",
	"testdata/realms/t199-shadow-f10-singleline/v.gno": "not closed with `@*/`",
	"testdata/realms/t199-shadow-f10-control/v.gno":    "not closed with `@*/`",
}

// TestRealmsGolden: -realms writes one golden per realm, beside it.
func TestRealmsGolden(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping realms golden sweep in -short mode")
	}
	for _, d := range realmDirs {
		paths, err := loadRealms(filepath.Join("testdata/realms", d))
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range paths {
			got, tr, err := translatePackage([]string{p}, false)
			if want, refused := refusedRealms[p]; refused {
				if err != nil || !strings.Contains(strings.Join(tr.errs, "\n"), want) {
					t.Errorf("%s: want the Ew invariant refused, got %v %v", p, err, tr.errs)
				}
				continue
			}
			if err != nil || len(tr.errs) > 0 {
				t.Fatalf("%s: %v %v", p, err, tr.errs)
			}
			// .vpr.golden: the corpus goldens (*.vpr) are pinned byte-identical.
			golden := realmVpr(p, "") + ".golden"
			if *update {
				if err := os.WriteFile(golden, []byte(got), 0o644); err != nil {
					t.Fatal(err)
				}
				continue
			}
			want, err := os.ReadFile(golden)
			if err != nil {
				t.Fatalf("no golden file; run go test -update: %v", err)
			}
			if string(want) != got {
				t.Errorf("%s changed:\n%s", golden, firstDiff(string(want), got))
			}
		}
	}
}

func realmText(t *testing.T, dir, file string) string {
	t.Helper()
	if _, err := loadRealms(filepath.Join("testdata/realms", dir)); err != nil {
		t.Fatal(err)
	}
	got, tr, err := translatePackage([]string{filepath.Join("testdata/realms", dir, file)}, false)
	if err != nil || len(tr.errs) > 0 {
		t.Fatalf("%v %v", err, tr.errs)
	}
	return got
}

// TestStampCarriesTheWrite: Bump's write check rests on the allocation's
// stamp alone; -no-stamps drops it and keeps the check.
func TestStampCarriesTheWrite(t *testing.T) {
	with := realmText(t, "stamp", "v.gno")
	noStamps = true
	without := realmText(t, "stamp", "v.gno")
	noStamps = false
	check := "assert rlm(r) == 1 // write check: " + writeCheckMsg
	for _, s := range []string{with, without} {
		if !strings.Contains(s, check) {
			t.Fatalf("no write check on r.Bps:\n%s", s)
		}
	}
	if !strings.Contains(with, "inhale rlm(tmp0) == 1") || strings.Contains(without, "inhale rlm(") {
		t.Errorf("the stamp is not exactly what -no-stamps removes")
	}
}

// TestOwnTypeOwesOwned: a *T of V's own type may point into another realm's
// object, so a write through a received one owes owned(p), inferred and
// printed; an own global and an own map are V's (an own package var).
func TestOwnTypeOwesOwned(t *testing.T) {
	if s := realmText(t, "owned", "v.gno"); !strings.Contains(s, "requires rlm(r) == 1") ||
		!strings.Contains(s, "assert rlm(r) == 1") {
		t.Errorf("owned(r) or its check is missing:\n%s", s)
	}
	dir := t.TempDir()
	src := `// PKGPATH: gno.land/r/x/own

package own

type T struct{ n int }

var g = &T{}

var m = map[string]int{}

func Set(cur realm, p *T) {
	p.n = 1
	g.n = 2
	m["a"] = 3
}
`
	p := filepath.Join(dir, "own.gno")
	if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	got, tr, err := translatePackage([]string{p}, false)
	if err != nil || len(tr.errs) > 0 {
		t.Fatalf("%v %v", err, tr.errs)
	}
	if strings.Count(got, "write check") != 3 || !strings.Contains(got, "requires rlm(p) == 1 // inferred: owned(p)") ||
		!strings.Contains(got, "inhale rlm(globals().glob_m) == 1 // an own package var") {
		t.Errorf("want three checks, owned(p) inferred, m an own package var:\n%s", got)
	}
	if line := requiresLine(tr.entryRequires([]string{p}, got)); !strings.Contains(line, "Set: owned(p)") {
		t.Errorf("REQUIRES does not name the inferred owned(p): %q", line)
	}
}

// TestChallengerHoles: the three holes T102's challenger found stay closed.
func TestChallengerHoles(t *testing.T) {
	star := realmText(t, "chal-star", "v.gno")
	if i := strings.Index(star, "method PokeStar"); i < 0 || !strings.Contains(star[i:], "assert rlm(p) == 1") {
		t.Errorf("*p = v is not checked:\n%s", star)
	}
	if s := realmText(t, "chal-owntype", "v.gno"); !strings.Contains(s, "requires rlm(p) == 1 // inferred: owned(p)") {
		t.Errorf("Set does not owe owned(p):\n%s", s)
	}
	// The pager hole: a method result handed out was stamped as ours. The call
	// is refused now, for the pager may write what its tree gives back.
	if _, err := loadRealms(filepath.Join("testdata/realms", "chal-pager")); err != nil {
		t.Fatal(err)
	}
	_, pager, err := translatePackage([]string{"testdata/realms/chal-pager/a.gno"}, false)
	if want := refusedRealms["testdata/realms/chal-pager/a.gno"]; err != nil || !strings.Contains(strings.Join(pager.errs, "\n"), want) {
		t.Errorf("want the pager's page refused, got %v %v", err, pager.errs)
	}
	dir := t.TempDir()
	p := filepath.Join(dir, "d.gno")
	src := "// PKGPATH: gno.land/r/x/d\n\npackage d\n\nimport \"gno.land/p/nt/grc721/royalty/v0\"\n\nfunc F(cur realm, b *royalty.RoyaltyInfo) {\n\t(*b).Bps = 9\n}\n"
	if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	_, tr, err := translatePackage([]string{p}, false)
	if err != nil || len(tr.errs) != 1 || !strings.Contains(tr.errs[0], "explicit dereference (*p).Bps") {
		t.Errorf("(*b).Bps = 9 not refused by name: %v %q", err, tr.errs)
	}
}

// TestNoPathNoModel: a file whose package path is unknown gets no stamps
// and owned(p) is refused there.
func TestNoPathNoModel(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "x.gno")
	src := "package x\n\ntype T struct{ n int }\n\n// @ requires owned(p)\nfunc Set(p *T) { p.n = 1 }\n"
	if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	got, tr, err := translatePackage([]string{p}, false)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(got, "rlm(") || len(tr.errs) != 1 || !strings.Contains(tr.errs[0], "owned(p) needs the package path") {
		t.Errorf("errs %q:\n%s", tr.errs, got)
	}
}
