package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// The verdict is the weakest link. These are the cases where a run that
// looks clean is not one, and reporting them as PROVED is the failure this
// whole scheme exists to avoid.
func TestVerdictTakesTheWorst(t *testing.T) {
	base := func() *cert {
		return &cert{
			Package: certPackage{Scope: "package"},
			Result: certResult{
				Proved:  []string{"A", "B"},
				Vacuity: certVacuity{Contracts: "PASS", Bodies: "PASS"},
			},
		}
	}
	for _, tc := range []struct {
		name     string
		verified bool
		mutate   func(*cert)
		want     string
	}{
		{"clean package", true, nil, verdictProved},
		{"backend said no", false, nil, verdictFailed},
		{"nothing translated", true, func(c *cert) { c.Result.Proved = nil }, verdictNothing},
		{"an assumed contract", true, func(c *cert) { c.Result.Assumed = []string{"A"} }, verdictPartial},
		{"a premise", true, func(c *cert) { c.Result.Premises = []string{"p"} }, verdictPartial},
		{"a refused construct", true, func(c *cert) { c.Result.Refused = []string{"r"} }, verdictPartial},
		{"an excerpt is never PROVED", true, func(c *cert) { c.Package.Scope = "excerpt" }, verdictPartial},
		{"a vacuous contract", true, func(c *cert) {
			c.Result.Vacuity = certVacuity{Contracts: "VACUOUS", Bodies: "PASS", Vacuous: []string{"A"}}
		}, verdictVacuous},
		{"vacuity could not be read", true, func(c *cert) {
			c.Result.Vacuity = certVacuity{Contracts: "INCONCLUSIVE", Bodies: "PASS"}
		}, verdictInconclusive},
		{"a body never reached", true, func(c *cert) {
			c.Result.Vacuity = certVacuity{Contracts: "PASS", Bodies: "VACUOUS", Vacuous: []string{"B"}}
		}, verdictVacuous},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := base()
			if tc.mutate != nil {
				tc.mutate(c)
			}
			got, summary := verdictOf(c, tc.verified)
			if got != tc.want {
				t.Errorf("verdict %s, want %s (%s)", got, tc.want, summary)
			}
			if summary == "" {
				t.Error("no summary, so a reader is told the verdict and not its price")
			}
		})
	}
}

// A summary that says "8 functions proved" and stops is the lie this field
// exists to prevent.
func TestSummaryNamesThePremises(t *testing.T) {
	c := &cert{
		Package: certPackage{Scope: "excerpt", Path: "gno.land/p/nt/grc20/v0"},
		Result: certResult{
			Proved:         []string{"a", "b"},
			Premises:       []string{"p1", "p2"},
			PremisesTested: []string{"p3"},
			Vacuity:        certVacuity{Contracts: "PASS", Bodies: "PASS"},
		},
	}
	_, summary := verdictOf(c, true)
	for _, want := range []string{"2 premises assumed that nothing checks", "1 premise assumed and tested on the VM by an oracle (check-premises.sh)", "an excerpt of gno.land/p/nt/grc20/v0"} {
		if !strings.Contains(summary, want) {
			t.Errorf("summary %q does not say %q", summary, want)
		}
	}
}

// The source hash is what binds a claim to code, so two different packages
// must not hash alike -- including two whose text concatenates the same.
func TestSourceHashIsCanonical(t *testing.T) {
	dir := t.TempDir()
	write := func(name, body string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	a, b := write("a.gno", "package x\n"), write("b.gno", "func f() {}\n")
	if hashFiles([]string{a, b}) != hashFiles([]string{b, a}) {
		t.Error("the hash depends on the order the files were listed")
	}

	split := write("c.gno", "package x\nfunc f() {}\n")
	if hashFiles([]string{a, b}) == hashFiles([]string{split}) {
		t.Error("two files hash the same as one holding their concatenation")
	}

	before := hashFiles([]string{a, b})
	write("b.gno", "func f() { g() }\n")
	if before == hashFiles([]string{a, b}) {
		t.Error("an edit to a file did not change the package hash")
	}
}

// A certificate records the source it was run on, so check-backends.sh can
// reconstruct it for -recheck instead of skipping the record.
func TestCertRecordsSource(t *testing.T) {
	dir := t.TempDir()
	a := filepath.Join(dir, "a.gno")
	b := filepath.Join(dir, "b.gno")
	for _, p := range []string{a, b} {
		if err := os.WriteFile(p, []byte("package x\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	paths := []string{a, b}
	p := certPackageFor("gno.land/p/x", "package", paths)
	if !reflect.DeepEqual(p.Source, paths) {
		t.Errorf("package.source = %v, want %v", p.Source, paths)
	}
	data, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatal(err)
	}
	if _, ok := m["source"]; !ok {
		t.Errorf("no package.source in %s", data)
	}
}

// An empty list and a nil list say the same thing, and a re-check that
// called them different would report a difference that is not one.
func TestDiffIgnoresNilVersusEmpty(t *testing.T) {
	want := certResult{Proved: []string{"a"}, Assumed: nil, Vacuity: certVacuity{Contracts: "PASS", Bodies: "PASS"}}
	got := certResult{Proved: []string{"a"}, Assumed: []string{}, Vacuity: certVacuity{Contracts: "PASS", Bodies: "PASS"}}
	if d := compareResults(want, got, nil); len(d) != 0 {
		t.Errorf("reported a difference: %v", d)
	}
	got.Assumed = []string{"A"}
	if d := compareResults(want, got, nil); len(d) != 1 {
		t.Errorf("a new assumed contract should be one difference, got %v", d)
	}
}

func loadV1Fixture(t *testing.T) cert {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "cert", "v1.json"))
	if err != nil {
		t.Fatal(err)
	}
	var c cert
	if err := json.Unmarshal(data, &c); err != nil {
		t.Fatal(err)
	}
	return c
}

func TestSchemaRowsCurrent(t *testing.T) {
	skip, reason, err := schemaRows(certSchema)
	if err != nil || len(skip) != 0 || reason != "" {
		t.Errorf("v2 should compare every row: skip %v, reason %q, err %v", skip, reason, err)
	}
}

func TestSchemaRowsV1(t *testing.T) {
	skip, reason, err := schemaRows("gnoprove/cert/v1")
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"premises", "premisesTested", "measures"}; !reflect.DeepEqual(skip, want) {
		t.Errorf("skip %v, want %v", skip, want)
	}
	if reason != "meaning changed in v2" {
		t.Errorf("reason %q", reason)
	}
}

func TestSchemaRowsUnknown(t *testing.T) {
	for _, s := range []string{"", "gnoprove/cert/v3", "other/cert/v1"} {
		if _, _, err := schemaRows(s); err == nil {
			t.Errorf("schema %q accepted", s)
		}
	}
}

// A v1 record rechecked today: rows whose meaning moved must not show up as
// differences, and every other row still must.
func TestRecheckV1FixtureSkipsChangedRows(t *testing.T) {
	want := loadV1Fixture(t)
	skip, _, err := schemaRows(want.Schema)
	if err != nil {
		t.Fatal(err)
	}
	got := want.Result
	got.Premises = []string{"gno0p9_address_String"}
	got.PremisesTested = []string{"gno0p9_realm_IsUser", "gno0p9_realm_IsCurrent"}
	got.Measures = []string{"gno0p9_Ownable_OwnedBy: (no measure: terminates in one step)"}
	if d := compareResults(want.Result, got, skip); len(d) != 0 {
		t.Errorf("skipped rows reported as differences: %v", d)
	}
	if d := compareResults(want.Result, got, nil); len(d) != 3 {
		t.Errorf("without the skip list, want 3 differences, got %v", d)
	}
}

func TestRecheckV1FixtureStillDiffs(t *testing.T) {
	want := loadV1Fixture(t)
	skip, _, err := schemaRows(want.Schema)
	if err != nil {
		t.Fatal(err)
	}
	got := want.Result
	got.Proved = want.Result.Proved[:2]
	d := compareResults(want.Result, got, skip)
	if len(d) != 1 || !strings.HasPrefix(d[0], "proved:") {
		t.Errorf("a lost proof should be one proved difference, got %v", d)
	}
}

func TestCallArgsAcceptsV1(t *testing.T) {
	c := loadV1Fixture(t)
	if c.Schema != "gnoprove/cert/v1" {
		t.Fatalf("fixture schema %q", c.Schema)
	}
	if _, _, err := schemaRows(c.Schema); err != nil {
		t.Fatalf("the callargs gate rejects v1: %v", err)
	}
	null, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	defer null.Close()
	stdout := os.Stdout
	os.Stdout = null
	defer func() { os.Stdout = stdout }()
	if rc := printCallArgs(filepath.Join("testdata", "cert", "v1.json"), "gno.land/r/nt/attest"); rc != 0 {
		t.Errorf("printCallArgs returned %d", rc)
	}
}

// v2 splits premises into untested and tested; the registry counts both.
func TestCallArgsCountsEveryPremise(t *testing.T) {
	c := loadV1Fixture(t)
	c.Schema = certSchema
	c.Result.Premises = []string{"p1", "p2"}
	c.Result.PremisesTested = []string{"t1", "t2", "t3"}
	data, err := json.Marshal(c)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "v2.json")
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	args := callArgs(path)
	if got := shellQuote(args[len(args)-1]); got != "'5'" {
		t.Errorf("premise argument = %s, want '5'", got)
	}
}

// get-z3.sh's VERSION names the Z3, from <dir>/bin as -z3 is given it.
func TestZ3LabelFromVersionFile(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "bin")
	if err := os.Mkdir(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "VERSION"), []byte("5.3.3\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := z3Label(bin); got != "5.3.3" {
		t.Errorf("z3Label = %q, want 5.3.3", got)
	}
}

// A certificate names its backend by digest or is not written.
func TestCertRefusesFloatingImage(t *testing.T) {
	const pinned = "ghcr.io/viperproject/gobra@sha256:866c80ba6435841e106896f414a4a38cda71e4bb85de25e9bd00bc2d718843f4"
	none := func(string) string { return "" }
	if _, err := certImage("ghcr.io/viperproject/gobra:latest", none); err == nil {
		t.Error("a tag with no digest was accepted")
	}
	if got, err := certImage("ghcr.io/viperproject/gobra:latest", func(string) string { return pinned }); err != nil || got != pinned {
		t.Errorf("a tag with a local digest: %q, %v; want the digest", got, err)
	}
	asked := false
	if got, err := certImage(pinned, func(string) string { asked = true; return "" }); err != nil || got != pinned || asked {
		t.Errorf("-image ref@sha256 must run as given: %q, %v, inspected %v", got, err, asked)
	}
	if pinnedImage != pinned || image != pinned {
		t.Errorf("default image %q is not the pinned digest", image)
	}
}

// -recheck refuses another backend unless asked, and before any prover runs.
func TestRecheckPinsImage(t *testing.T) {
	const other = "ghcr.io/viperproject/gobra@sha256:5e96431b06c2e6209aa767df9153bb4cf8b2620598598f1d7d3f3a74c09c14f9"
	if err := recheckImage(other, pinnedImage, false); err == nil || !strings.Contains(err.Error(), "IMAGE DIFFERS") {
		t.Errorf("another digest was accepted: %v", err)
	}
	if err := recheckImage("ghcr.io/viperproject/gobra:latest", pinnedImage, false); err == nil {
		t.Error("a recorded tag was accepted")
	}
	if err := recheckImage(other, pinnedImage, true); err != nil {
		t.Errorf("-recheck-any-image refused: %v", err)
	}
	if err := recheckImage("mirror.example/gobra@"+digestOf(pinnedImage), pinnedImage, false); err == nil || !strings.Contains(err.Error(), "IMAGE DIFFERS") {
		t.Errorf("a spoofed registry/repo with matching digest was accepted without -recheck-any-image: %v", err)
	}
	if err := recheckImage("mirror.example/gobra@"+digestOf(pinnedImage), pinnedImage, true); err != nil {
		t.Errorf("-recheck-any-image refused mirror with same digest: %v", err)
	}

	dir := t.TempDir()
	src := filepath.Join(dir, "a.gno")
	if err := os.WriteFile(src, []byte("package a\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	c := loadV1Fixture(t)
	c.Package.SrcHash = hashFiles([]string{src})
	c.Backend.Image = other
	data, err := json.Marshal(c)
	if err != nil {
		t.Fatal(err)
	}
	cp := filepath.Join(dir, "c.json")
	if err := os.WriteFile(cp, data, 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := os.Create(filepath.Join(dir, "out"))
	if err != nil {
		t.Fatal(err)
	}
	defer out.Close()
	stdout := os.Stdout
	os.Stdout = out
	rc := recheckCert(cp, src, "", false, false)
	os.Stdout = stdout
	said, _ := os.ReadFile(out.Name())
	if rc != 1 || !strings.Contains(string(said), "IMAGE DIFFERS") {
		t.Errorf("recheck on another image returned %d: %s", rc, said)
	}
}

// -version names what a certificate records: version, digest, Z3 label.
func TestPrintVersion(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "VERSION"), []byte("5.3.3\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GNOPROVE_Z3", dir)
	defer func(v string) { version = v }(version)
	version = "v9.9.9"
	var b bytes.Buffer
	printVersion(&b, "")
	got := b.String()
	for _, want := range []string{"gnoprove v9.9.9\n", "\nimage " + pinnedImage + "\n", "\nz3 5.3.3\n"} {
		if !strings.Contains(got, want) {
			t.Errorf("-version = %q, want %q in it", got, want)
		}
	}
	if proverVersion() != "v9.9.9" {
		t.Errorf("proverVersion = %q, want the -ldflags version", proverVersion())
	}
	t.Setenv("GNOPROVE_Z3", filepath.Join(dir, "none"))
	b.Reset()
	printVersion(&b, "")
	if !strings.Contains(b.String(), "\nz3 image default\n") {
		t.Errorf("-version with no VERSION = %q, want z3 image default", b.String())
	}
}

// A permission clause is the separation premise's business; anything else
// in a requires is an obligation the caller owes, printed as written.
func TestPermissionOnly(t *testing.T) {
	preds := map[string]bool{"Tree": true}
	for clause, want := range map[string]bool{
		"owns(x.a) && reads(x.b, 1/4)":                         true,
		"(ownsAll(s)) && Tree(t)":                              true,
		"for each k, x in rs.Roles: owns(Tree(x.Holders))":     true,
		"for each k, x in rs.Roles: x != nil && reads(x.Name)": false,
		"u != nil && f(u) != u ==> owns(u.a)":                  false,
		"ownsAll(s) && len(s) <= cap(s)":                       false,
		"owns(a) || owns(b)":                                   false,
		"statusOf(g, p) != nil":                                false,
	} {
		if got := permissionOnly(clause, preds); got != want {
			t.Errorf("permissionOnly(%q) = %v, want %v", clause, got, want)
		}
	}
	if got := stripClauseComment(`ps == p && s == "a//b" // why`); got != `ps == p && s == "a//b"` {
		t.Errorf("comment not stripped: %q", got)
	}
}

func TestUsersStoreRequires(t *testing.T) {
	paths := []string{"corpus/gno.land/r/sys/users/store.gno"}
	vpr, tr, err := translatePackage(paths, false)
	if err != nil {
		t.Fatal(err)
	}
	line := requiresLine(tr.entryRequires(paths, vpr))
	for _, f := range []string{"(*UserData).UpdateName: u != nil", "(*UserData).UpdateNameIgnoreCanonical: u != nil", "(*UserData).Delete: u != nil"} {
		if !strings.Contains(line, f) {
			t.Errorf("REQUIRES misses %s: %s", f, line)
		}
	}
	if strings.Contains(line, "updateName") {
		t.Errorf("REQUIRES names an unexported function: %s", line)
	}
	cov, all := excerptCoverage(paths, gnoNamesOf(tr, tr.emitted))
	if all || !strings.HasSuffix(cov, " exported functions of gno.land/r/sys/users") {
		t.Errorf("coverage %q (all %v)", cov, all)
	}
}

func TestRequiresCompared(t *testing.T) {
	want := certResult{Requires: []certRequire{{"F", "x > 0"}}}
	if d := compareResults(want, certResult{}, nil); len(d) != 1 || !strings.HasPrefix(d[0], "requires:") {
		t.Errorf("a dropped precondition is not a difference: %v", d)
	}
	if d := compareResults(certResult{}, certResult{Requires: want.Requires}, nil); len(d) != 0 {
		t.Errorf("a record with no requires field was compared: %v", d)
	}
	if dir, _ := excerptOf([]string{"testdata/bad.gno"}); dir != "" {
		t.Errorf("an unpaired file has a pair: %s", dir)
	}
}

// A certificate's nopanic list is part of what it claims: an edited list
// must make -recheck fail (challenge6 N5).
func TestNopanicCompared(t *testing.T) {
	want := certResult{Nopanic: []string{"F"}}
	if d := compareResults(want, certResult{}, nil); len(d) != 1 || !strings.HasPrefix(d[0], "nopanic:") {
		t.Errorf("a dropped nopanic claim is not a difference: %v", d)
	}
	got := certResult{Nopanic: []string{"F", "G"}}
	if d := compareResults(want, got, nil); len(d) != 1 {
		t.Errorf("an added nopanic claim is not a difference: %v", d)
	}
	if d := compareResults(certResult{}, certResult{Nopanic: []string{}}, nil); len(d) != 0 {
		t.Errorf("nil and empty differ: %v", d)
	}
}

// A certificate is published: no absolute path-flag value goes in it; a
// relative one (a path inside the repo) stays.
func TestCertArgsNoLocalPath(t *testing.T) {
	const dir = "/abs/dir"
	args := []string{"-excerpt=true", "-z3=" + dir, "-z3", dir, "-speclib=corpus/spec"}
	for f := range pathFlags {
		args = append(args, "-"+f+"="+dir, "--"+f, dir)
	}
	c := newCert("silicon", dir, "gno.land/p/x", "excerpt", nil, args)
	b, err := json.Marshal(c)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(b), dir) {
		t.Errorf("certificate records %s:\n%s", dir, b)
	}
	for _, keep := range []string{"-excerpt=true", "-speclib=corpus/spec"} {
		if !slices.Contains(c.Prover.Args, keep) {
			t.Errorf("args lost %s: %v", keep, c.Prover.Args)
		}
	}

	// An absolute -speclib still leaves a trace: its content, not its path.
	shipped, err := shippedSpecs.ReadFile("speclib/avl/map.spec")
	if err != nil {
		t.Fatal(err)
	}
	certJSON := func(speclib string) string {
		args := []string{"-excerpt=true"}
		if speclib != "" {
			args = append(args, "-speclib="+speclib)
		}
		b, err := json.Marshal(newCert("silicon", "", "gno.land/p/x", "excerpt", nil, args))
		if err != nil {
			t.Fatal(err)
		}
		if speclib != "" && strings.Contains(string(b), speclib) {
			t.Errorf("certificate records %s:\n%s", speclib, b)
		}
		return string(b)
	}
	lib := func(spec string) string {
		d := t.TempDir()
		check(os.MkdirAll(filepath.Join(d, "avl"), 0o755))
		check(os.WriteFile(filepath.Join(d, "avl", "map.spec"), []byte(spec), 0o644))
		return d
	}
	none, changed := certJSON(""), certJSON(lib(string(shipped)+"\n// changed\n"))
	if none == changed {
		t.Errorf("a changed -speclib leaves no trace:\n%s", changed)
	}
	if changed == certJSON(lib(string(shipped))) {
		t.Errorf("two different -speclib contents give the same certificate")
	}

	// The loader follows links, so the digest does: a linked root and a linked
	// .spec each hash their target, and change with it.
	empty := localDigest(t.TempDir())
	target := lib("A")
	root := filepath.Join(t.TempDir(), "lib")
	check(os.Symlink(target, root))
	linked := t.TempDir()
	check(os.MkdirAll(filepath.Join(linked, "avl"), 0o755))
	check(os.Symlink(filepath.Join(target, "avl", "map.spec"), filepath.Join(linked, "avl", "map.spec")))
	for _, d := range []string{root, linked} {
		before := localDigest(d)
		check(os.WriteFile(filepath.Join(target, "avl", "map.spec"), []byte(before), 0o644))
		if after := localDigest(d); before == empty || after == before {
			t.Errorf("%s: digest %s, then %s after the target changed (empty dir: %s)", d, before, after, empty)
		}
	}

	// A dangling link (an editor lock file) is skipped, as the loader skips it:
	// the digest still tells libraries apart.
	for _, spec := range []string{"B", "C"} {
		d := lib(spec)
		want := localDigest(d)
		check(os.Symlink(filepath.Join(d, "gone"), filepath.Join(d, "avl", ".#x.spec")))
		if got := localDigest(d); got != want || !strings.HasPrefix(got, "<local>@sha256:") {
			t.Errorf("dangling .#x.spec in lib %q: digest %s, want %s", spec, got, want)
		}
	}
	if localDigest(lib("B")) == localDigest(lib("C")) {
		t.Errorf("two libraries give the same digest")
	}
}

// A certificate that no longer rechecks says why, not only that it differs.
func TestFailureLines(t *testing.T) {
	got := failureLines("Silicon started\n  a.vpr@3.4: warning: x might not be a trigger\n  [0] Assert might fail. Assertion a might not hold. (a.vpr@7.3)\nSilicon found 1 error")
	if len(got) != 1 || !strings.HasPrefix(got[0], "[0] Assert might fail") {
		t.Errorf("got %q", got)
	}
}
