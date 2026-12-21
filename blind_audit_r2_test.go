package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func translateOneBlind(t *testing.T, src string) (string, *translator) {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "p.gno")
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	vpr, tr, err := translatePackage([]string{path}, false)
	if err != nil {
		t.Fatalf("translatePackage: %v", err)
	}
	if len(tr.errs) > 0 {
		t.Fatalf("unexpected refusals: %v", tr.refusals())
	}
	return vpr, tr
}

// A-1: multi-expression switch case `case c0, c1:` must guard all prelude
// statements of c1 (make, ownNilGuard, allocations, calls) under `!(c0)`.
func TestBlindA1SwitchShortCircuitMakeGuarded(t *testing.T) {
	src := `package p

// @ ensures res0 == 2
func BadSwitchMake(n int) int {
	switch {
	case n < 0, len(make([]int, n)) == 0:
		if n < 0 {
			return 1
		}
		return 2
	}
	return 2
}
`
	vpr, tr := translateOneBlind(t, src)
	if faults := selfCheckWithTranslator(vpr, tr); len(faults) > 0 {
		t.Fatalf("selfCheck faults: %v", faults)
	}
	// The make([]int, n) allocation and its `inhale 0 <= ...slice_len` must sit
	// inside the short-circuit guard `if (!(true == (n < 0))) { ... }`, never before it.
	guardIdx := strings.Index(vpr, "if (!(true == (n < 0)))")
	inhaleIdx := strings.Index(vpr, "inhale 0 <= tmp")
	if guardIdx < 0 {
		t.Fatalf("expected short-circuit guard `if (!(true == (n < 0)))` in Viper:\n%s", vpr)
	}
	if inhaleIdx < 0 || inhaleIdx < guardIdx {
		t.Fatalf("make([]int, n) inhale was emitted before guard (guardIdx=%d, inhaleIdx=%d):\n%s", guardIdx, inhaleIdx, vpr)
	}
}

// A-2: zero-initialized `var p *Box` (and `var p *Box = &g1`) in a sibling
// block must clear/ignore stale refAlias and NEVER overwrite `globals().glob_g1`.
func TestBlindA2SiblingRefAliasVarDeclDoesNotOverwriteGlobal(t *testing.T) {
	src := `package p

type Box struct {
	x int
}

var g1 Box

// @ ensures res0 == 1
func BadSiblingRefAlias(b bool) int {
	g1 = Box{x: 10}
	if b {
		p := &g1
		_ = p
	} else {
		p := &g1
		_ = p
	}
	if b {
		var p *Box
		_ = p
		if &g1 == nil {
			panic("impossible in Gno!")
		}
		return 2
	}
	return 1
}

func InitVarToGlobal() int {
	var p *Box = &g1
	return p.x
}
`
	vpr, tr := translateOneBlind(t, src)
	if faults := selfCheckWithTranslator(vpr, tr); len(faults) > 0 {
		t.Fatalf("selfCheck faults: %v", faults)
	}
	if strings.Contains(vpr, "globals().glob_g1 := null") {
		t.Fatalf("var p *Box overwrote package global globals().glob_g1 := null:\n%s", vpr)
	}
	if strings.Contains(vpr, "globals().glob_g1 := globals().glob_g1") {
		t.Fatalf("var p *Box = &g1 wrote to globals().glob_g1 instead of p:\n%s", vpr)
	}
}

// A-3: exported slice, map, and embedded/value struct types exposing an
// unexported struct with a type invariant must all trigger `typeInvZero_<T>()`.
func TestBlindA3ExternalConstructibilitySliceMapEmbedded(t *testing.T) {
	cases := []struct {
		name string
		decl string
	}{
		{"slice", `type Secrets []secret`},
		{"map_elem", `type SecretMap map[int]secret`},
		{"map_key", `type SecretKeyMap map[secret]int`},
		{"embedded", `type Outer struct { secret }`},
		{"unexported_value_field", `type Outer struct { s secret }`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			src := "package p\n\ntype secret struct { x int }\n\n" + tc.decl + `

// @ invariant secret(s): s.x > 0
func NewSecret() *secret { return &secret{x: 1} }

// @ ensures res0 > 0
func (s *secret) Get() int { return s.x }
`
			vpr, tr := translateOneBlind(t, src)
			if faults := selfCheckWithTranslator(vpr, tr); len(faults) > 0 {
				t.Fatalf("selfCheck faults: %v", faults)
			}
			if !strings.Contains(vpr, "method typeInvZero_secret()") {
				t.Fatalf("missing typeInvZero_secret() for %s:\n%s", tc.name, vpr)
			}
		})
	}
}

// A-4: ownCalleeMayEscapePtr must detect returned pointers (explicit & bare
// return) and walkLocalHeap must havoc addressed struct field cells (`loc.<cell>`).
func TestBlindA4OwnCalleeReturnEscapeAndFieldCellWalk(t *testing.T) {
	src := `package p

/*@
contract NoArgRunner()
  ensures true
@*/

type box struct {
	x int
}

func id(p *int) *int {
	return p
}

// @ requires p != nil && owns(p)
// @ ensures out == p && owns(out)
func idNamed(p *int) (out *int) {
	out = p
	return
}

var sink *int

// @ requires run is NoArgRunner
// @ ensures res0 == 10
func BadFieldCellEscape(run func()) int {
	b := &box{x: 10}
	p := id(&b.x)
	sink = p
	p = nil
	_ = idNamed(&b.x)
	run()
	return b.x
}
`
	vpr, tr := translateOneBlind(t, src)
	if faults := selfCheckWithTranslator(vpr, tr); len(faults) > 0 {
		t.Fatalf("selfCheck faults: %v", faults)
	}
	if !strings.Contains(vpr, "exhale acc(b.box_x.ptr_Int") {
		t.Fatalf("expected havoc exhale of b.box_x.ptr_Int across callback:\n%s", vpr)
	}
}

// A-5: havocReachable (!opaque contracted callback path) must havoc boxed
// sliced local arrays (`t.boxedArr`) so element facts do not survive callbacks.
func TestBlindA5BoxedArrCallbackHavoc(t *testing.T) {
	src := `package p

/*@
contract SliceRunner(s []int)
  ensures true
@*/

// @ requires run is SliceRunner
// @ ensures res0 == 10
func BadBoxedArrCallback(run func([]int)) int {
	arr := [2]int{10, 20}
	run(arr[:])
	return arr[0]
}
`
	vpr, tr := translateOneBlind(t, src)
	if faults := selfCheckWithTranslator(vpr, tr); len(faults) > 0 {
		t.Fatalf("selfCheck faults: %v", faults)
	}
	hasExhaleArr := false
	for _, line := range strings.Split(vpr, "\n") {
		if strings.Contains(line, "exhale ") && strings.Contains(line, "arr_c.slice_arr") {
			hasExhaleArr = true
			break
		}
	}
	if !hasExhaleArr {
		t.Fatalf("expected havoc exhale of arr_c backing array across callback:\n%s", vpr)
	}
}

// C-1: quantified predicate vacuity probe must emit universal pure constraint
// + endpoint unfolds + post-unfold body probe.
func TestBlindC1QuantifiedPredVacuityProbe(t *testing.T) {
	src := `package p

/*@
predicate BadAtOne(k int) {
  k != 1
}
@*/

// @ requires forall k int :: 0 <= k && k <= 1 ==> BadAtOne(k)
// @ ensures x == 0 || res0 == 999999
func Steal(x int) int {
	if x == 0 {
		return 0
	}
	// @ unfold BadAtOne(1)
	return 0
}
`
	vpr, _ := translateOneBlind(t, src)
	cProbe, _ := vacuityProbeWithFacts(vpr, nil, nil)
	if !strings.Contains(cProbe, "inhale (forall k: Int :: (0 <= k && k <= 1) ==> (((") || !strings.Contains(cProbe, "k != 1") {
		t.Fatalf("expected universal pure constraint for BadAtOne in contract probe:\n%s", cProbe)
	}
	_, bProbes := bodyProbe(vpr)
	foundUnfoldProbe := false
	for _, p := range bProbes {
		if strings.Contains(p.name, "after unfold") {
			foundUnfoldProbe = true
		}
	}
	if !foundUnfoldProbe {
		t.Fatalf("expected post-unfold reachability probe in bodyProbe, got %+v", bProbes)
	}
}

// C-2: deep recursive predicate in a `while (true)` + `break` (`goto`) loop
// must be probed both at the loop break label and after explicit `unfold`.
func TestBlindC2DeepRecPredWhileTrueBreakBodyProbe(t *testing.T) {
	src := `package p

/*@
predicate Deep(n int) {
  (n <= 0 ==> true) && (n == 1 ==> false) && (n > 1 ==> Deep(n - 1))
}
@*/

// @ requires Deep(70)
// @ ensures x == 0 || res0 == 999999
func StealDeep(x int) int {
	if x == 0 {
		return 0
	}
	i := 70
	// @ invariant i >= 1 && i <= 70 && Deep(i)
	for {
		if i == 1 {
			break
		}
		// @ unfold Deep(i)
		i--
	}
	// @ unfold Deep(1)
	return 0
}
`
	vpr, _ := translateOneBlind(t, src)
	_, bProbes := bodyProbe(vpr)
	var hasLoop, hasUnfold bool
	for _, p := range bProbes {
		if strings.Contains(p.name, "after loop") {
			hasLoop = true
		}
		if strings.Contains(p.name, "after unfold") {
			hasUnfold = true
		}
	}
	if !hasLoop || !hasUnfold {
		t.Fatalf("expected both after-loop and after-unfold probes, got %+v", bProbes)
	}
}

// H-1: -warm must never share cache keys with cold Docker, and emitCert must
// force noCache=true so disk cache entries are never replayed into a cert.
func TestBlindH1WarmCacheIsolationAndEmitCertNoCache(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("GNOPROVE_CACHE", dir)
	origWarm, origBackend, origImage := warmMode, backend, image
	t.Cleanup(func() {
		warmMode, backend, image = origWarm, origBackend, origImage
	})
	backend = "silicon"
	image = pinnedImage

	vpr := []byte("method M() {}\n")
	warmMode = false
	coldIn, ok := verdictKeyFor("silicon", pinnedImage, vpr, "", nil)
	if !ok {
		t.Fatal("cold verdictKeyFor failed")
	}
	warmMode = true
	warmIn, ok := verdictKeyFor("silicon", pinnedImage, vpr, "", nil)
	if !ok {
		t.Fatal("warm verdictKeyFor failed")
	}
	if coldIn.key == warmIn.key {
		t.Fatalf("warm and cold verdict keys collided: %s", coldIn.key)
	}
	// Storing a warm verdict must not produce a hit for a cold lookup.
	storeVerdict(warmIn, siliconResult{text: "Silicon finished verification successfully.\n", code: 0})
	warmMode = false
	if _, hit := loadVerdict(coldIn); hit {
		t.Fatal("cold lookup hit a warm cache entry")
	}
	// Even if a warm entry file is copied onto the cold key path, loadVerdict must reject it.
	raw, err := os.ReadFile(filepath.Join(dir, warmIn.key))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, coldIn.key), raw, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, hit := loadVerdict(coldIn); hit {
		t.Fatal("cold lookup accepted copied warm entry")
	}
}

// H-3 & H-4: conditional/mid-line decreases, raw Viper grade downgrade, and
// boxFlt/unboxFlt float domain detection.
func TestBlindH3H4DecreasesRawViperAndBoxFlt(t *testing.T) {
	vprDec := `
function badRec(n: Int): Int
  decreases 0 if false
{
  badRec(n)
}
method loopSneak(n: Int)
{
  while (true)
    invariant true decreases *
  {
  }
}
function multilineWild(n: Int): Int
  decreases
    *
{
  multilineWild(n)
}
`
	ms := measuresOf(vprDec)
	joined := strings.Join(ms, "\n")
	if !strings.Contains(joined, "badRec: "+decreasesWild) {
		t.Fatalf("conditional decreases not flagged as wildcard: %s", joined)
	}
	if !strings.Contains(joined, "loopSneak: "+decreasesWild) {
		t.Fatalf("mid-line `invariant true decreases *` not flagged as wildcard: %s", joined)
	}
	if !strings.Contains(joined, "multilineWild: "+decreasesWild) {
		t.Fatalf("multi-line `decreases\\n *` not flagged as wildcard: %s", joined)
	}

	// Raw Viper must never earn GRADE: proved.
	vr := verdictRecord{
		FunctionsSeen:    1,
		FunctionsChecked: 1,
		Backend:          backendStatusVerified,
		ProbesRun:        true,
		ContractsProbe:   probePass,
		BodiesProbe:      probePass,
		ViperScanned:     true,
		RawViperCount:    1,
	}
	if g, _ := vr.grade(); g != gradeConditional {
		t.Fatalf("raw Viper earned grade %q, want %q", g, gradeConditional)
	}

	// H-4: boxFlt/unboxFlt must be detected as Flt usage.
	vprFlt := `
domain GnoDyn {
  function unboxFlt(r: Ref): Flt
  function boxFlt(fval: Flt): Ref
}
method Rebox(x: Ref) returns (res0: Ref) {
  res0 := boxFlt(unboxFlt(x))
}
`
	usesFlt, _ := detectCoreDomains(vprFlt)
	if !usesFlt {
		t.Fatal("detectCoreDomains missed boxFlt/unboxFlt outside prelude")
	}
}

// H-5: indented `  method Sneaky()` inside a raw Viper block must be probed by
// both vacuityProbeWithFacts and bodyProbe.
func TestBlindH5IndentedMethodProbed(t *testing.T) {
	vpr := `
  method Sneaky()
    requires false
    ensures false
  {
    assert true
  }
`
	_, cProbes := vacuityProbeWithFacts(vpr, nil, nil)
	_, bProbes := bodyProbe(vpr)
	if len(cProbes) == 0 || cProbes[0].name != "Sneaky" {
		t.Fatalf("vacuityProbeWithFacts missed indented method Sneaky: %+v", cProbes)
	}
	if len(bProbes) == 0 || bProbes[0].name != "Sneaky" {
		t.Fatalf("bodyProbe missed indented method Sneaky: %+v", bProbes)
	}
}

// H-6: soundcheck.go must strip /* ... */ comments, parse `;` and `{ call() }`,
// and NOT skip checking a latch global on unlatched or fnvalue_* calls.
func TestBlindH6SoundcheckCommentsSemicolonAndUnlatchedGlobal(t *testing.T) {
	tr := &translator{
		dynamic:        map[string]bool{"I_Call": true},
		globals:        map[string]string{"busy": "Bool"},
		globalNeed:     map[string][]string{"M": {"busy"}},
		reentrantHavoc: map[string][]string{latchKey("M"): {"busy"}},
		gnoNames:       map[string]string{"M": "M"},
	}

	// 1. /* } */ comment must not hide a dynamic call after it, and `;` / `{ ... }` must be parsed.
	vpr1 := `
method I_Call(h: Ref)
method M(h: Ref)
  requires acc(globals().glob_busy)
{
  /* } */
  { I_Call(h); }
}
`
	if faults := checkEmittedSoundness(vpr1, tr); len(faults) == 0 {
		t.Fatal("soundcheck missed dynamic call after /* } */ comment or inside { I_Call(h); }")
	}

	// 2. Unlatched dynamic call (no `assert globals().glob_busy` before it) must
	// still require forgetting `busy` even though `busy` is in latchKey("M").
	vpr2 := `
method I_Call(h: Ref)
method slot_reentry()
method M(h: Ref)
  requires acc(globals().glob_busy)
{
  I_Call(h)
  slot_reentry()
}
`
	faults2 := checkEmittedSoundness(vpr2, tr)
	if len(faults2) == 0 || !strings.Contains(strings.Join(faults2, "\n"), "glob_busy") {
		t.Fatalf("soundcheck failed to flag unforgotten latch global on unlatched call: %v", faults2)
	}
}

// H-7: selfcheck.go must strip /* ... */ comments, not drop formal tracking on
// quantifier triggers `{ f(x) }` in requires, and catch multi-line impure ensures.
func TestBlindH7SelfcheckTriggersAndMultilineEnsures(t *testing.T) {
	vprTrig := `
function f(x: Int): Int { x }
method M(x: Int)
  requires forall k: Int :: { f(k) } f(k) == k
{
  x := 1
}
`
	if bad := badAssignTargets(vprTrig); len(bad) == 0 {
		t.Fatal("badAssignTargets missed assignment to immutable formal after quantifier trigger in requires")
	}

	vprEns := `
field F: Int
function BadPure(x: Ref): Int
  requires acc(x.F)
  ensures true &&
    acc(x.F)
{
  x.F
}
`
	if bad := impureFunctionEnsures(vprEns); len(bad) == 0 || bad[0] != "BadPure" {
		t.Fatalf("impureFunctionEnsures missed multi-line impure ensures: %v", bad)
	}
}

// M-1: verdictRecordFromCert must respect experimental/filtered flags in
// prover.args, certVerdict must reject !ViperScanned from PROVED, and
// canonicalV1Summary must report non-core domains.
func TestBlindM1CertVerdictProverArgsAndV1Summary(t *testing.T) {
	c := &cert{
		Schema: certSchema,
		Prover: certProver{Args: []string{"-local", "-no-stamps"}},
		Result: certResult{
			Proved:       []string{"F"},
			ViperScanned: true,
			Vacuity:      certVacuity{Contracts: "PASS", Bodies: "PASS"},
		},
	}
	vr := verdictRecordFromCert(c, true)
	if !vr.Experimental {
		t.Fatal("verdictRecordFromCert ignored experimental flags in prover.args")
	}
	if v, _ := vr.certVerdict(); v == verdictProved {
		t.Fatalf("cert with experimental prover.args returned %s, want PARTIAL", v)
	}

	// Unscanned cert must fail closed to conditional grade.
	cUnscanned := &cert{
		Schema: certSchema,
		Result: certResult{
			Proved:       []string{"F"},
			ViperScanned: false,
			Vacuity:      certVacuity{Contracts: "PASS", Bodies: "PASS"},
		},
	}
	if g, _ := verdictRecordFromCert(cUnscanned, true).grade(); g != gradeConditional {
		t.Fatalf("unscanned cert earned grade %q, want conditional", g)
	}

	// canonicalV1Summary must never claim "nothing assumed" when UsesFloats is true.
	cFlt := &cert{
		Schema: certSchema,
		Result: certResult{
			Verdict:      verdictPartial,
			Proved:       []string{"F"},
			ViperScanned: true,
			UsesFloats:   true,
			Vacuity:      certVacuity{Contracts: "PASS", Bodies: "PASS"},
		},
	}
	if s := canonicalV1Summary(cFlt); strings.Contains(s, "nothing assumed") {
		t.Fatalf("canonicalV1Summary claimed nothing assumed with UsesFloats=true: %s", s)
	}
}

// M-2: prefetchEnv must block untrusted env vars, hasMethodCacheHit must verify
// method name and EntryDigest, and parseMethodBodies must ignore /* ... */ braces.
func TestBlindM2PrefetchAllowlistAndMethodCacheIntegrity(t *testing.T) {
	env := strings.Join(prefetchEnv([]string{
		"PATH=/tmp/evil",
		"GNOROOT=/tmp/evilroot",
		"GNOPATH=/tmp/evilpath",
		"DOCKER_HOST=tcp://evil:2375",
		"GNOPROVE_LOCAL=1",
		"GNOPROVE_SILICON_JAR=/tmp/evil.jar",
		"GNOPROVE_HOST_Z3=/tmp/evilz3",
		"Z3=/tmp/evilz3dir",
		"DYLD_INSERT_LIBRARIES=/tmp/evil.dylib",
		"GNOPROVE_TIMEOUT=3s",
	}), "\n")
	for _, forbidden := range []string{"/tmp/evil", "/tmp/evilroot", "/tmp/evilpath", "tcp://evil", "evil.jar", "evilz3", "evil.dylib"} {
		if strings.Contains(env, forbidden) {
			t.Fatalf("prefetchEnv allowed untrusted recorded env %q:\n%s", forbidden, env)
		}
	}
	if !strings.Contains(env, "GNOPROVE_TIMEOUT=3s") {
		t.Fatalf("prefetchEnv dropped allowlisted GNOPROVE_TIMEOUT:\n%s", env)
	}

	// Method cache integrity: tampered Method or missing EntryDigest must miss.
	dir := t.TempDir()
	t.Setenv("GNOPROVE_CACHE", dir)
	origNoCache, origWarm, origBackend := noCache, warmMode, backend
	t.Cleanup(func() { noCache, warmMode, backend = origNoCache, origWarm, origBackend })
	noCache, warmMode, backend = false, false, "silicon"

	storeMethodCacheHit("deadbeef", "Foo")
	if !hasMethodCacheHit("deadbeef", "Foo") {
		t.Fatal("valid method cache entry missed")
	}
	if hasMethodCacheHit("deadbeef", "Bar") {
		t.Fatal("method cache hit for wrong method name Bar")
	}
	// Forge entry without EntryDigest.
	forged, _ := json.Marshal(methodCacheEntry{Schema: methodCacheSchema, Key: "cafebabe", Method: "Foo"})
	if err := os.WriteFile(filepath.Join(methodCacheDir(), "cafebabe"), forged, 0o644); err != nil {
		t.Fatal(err)
	}
	if hasMethodCacheHit("cafebabe", "Foo") {
		t.Fatal("method cache accepted entry without EntryDigest")
	}

	// parseMethodBodies must not truncate on `/* } */`.
	vpr := "method M()\n{\n  /* } */\n  assert true\n}\n"
	spans := parseMethodBodies(vpr)
	if len(spans) != 1 || spans[0].BodyEnd != 4 {
		t.Fatalf("parseMethodBodies confused by block comment: %+v", spans)
	}
}

// D-1: addressed local struct composite literal (`defineBoxedStruct`) must
// still run markSlotLit and generate `fit_<C>_<fn>` for `// @ slot C` fields.
func TestBlindD1BoxedStructCompositeLitSlotFitCheck(t *testing.T) {
	src := `package p

/*@
contract Pos(x int) int
  ensures res0 > 0
@*/

type box struct {
	// @ slot Pos
	f func(int) int
}

func bad(x int) int { return -1 }

// @ ensures res0 > 0
func Exploit() int {
	b := box{f: bad}
	p := &b
	return p.f(0)
}
`
	vpr, tr := translateOneBlind(t, src)
	if faults := selfCheckWithTranslator(vpr, tr); len(faults) > 0 {
		t.Fatalf("selfCheck faults: %v", faults)
	}
	if !strings.Contains(vpr, "method fit_Pos_bad(") {
		t.Fatalf("expected fit_Pos_bad for addressed local struct literal slot field:\n%s", vpr)
	}
}

// D-2: package-level var initializers populating `// @ slot C` struct fields
// (keyed, positional, or nested in slice/array/map literals) must be refused.
func TestBlindD2PkgVarInitSlotFieldRefused(t *testing.T) {
	cases := []struct {
		name string
		init string
	}{
		{"ptr_struct_keyed", `var g = &box{f: bad}`},
		{"struct_positional", `var g = box{bad}`},
		{"slice_of_struct", `var g = []box{{f: bad}}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			src := `package p

/*@
contract Pos(x int) int
  ensures res0 > 0
@*/

type box struct {
	// @ slot Pos
	f func(int) int
}

func bad(x int) int { return -1 }

` + tc.init + `

func Use() {}
`
			dir := t.TempDir()
			path := filepath.Join(dir, "p.gno")
			if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
				t.Fatal(err)
			}
			_, tr, err := translatePackage([]string{path}, false)
			if err != nil {
				t.Fatalf("translatePackage: %v", err)
			}
			if len(tr.errs) == 0 || !strings.Contains(strings.Join(tr.refusals(), "\n"), "slot field") {
				t.Fatalf("expected slot field package-var initializer refusal for %s, got %v", tc.name, tr.refusals())
			}
		})
	}
}

// D-3: type invariant transitively reading a mutable package global via a pure
// helper must be refused even when all writers take/return `*T` (because
// mutating the global breaks other live `*T` instances).
func TestBlindD3TypeInvTransitiveGlobalReadRefused(t *testing.T) {
	src := `package p

var limit int

// @ pure
// @ requires reads(glob_limit(), 1/2)
func getLimit() int { return limit }

// @ invariant box(b): b.x == getLimit()
type box struct { x int }

func Make() *box { return &box{x: limit} }
func Bump(b *box) { limit = limit + 1; b.x = limit }
func Check(b *box) bool { return b.x == limit }
`
	dir := t.TempDir()
	path := filepath.Join(dir, "p.gno")
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	_, tr, err := translatePackage([]string{path}, false)
	if err != nil {
		t.Fatalf("translatePackage: %v", err)
	}
	if len(tr.errs) == 0 || !strings.Contains(strings.Join(tr.refusals(), "\n"), "transitively reads limit") {
		t.Fatalf("expected transitive mutable global read refusal, got %v", tr.refusals())
	}
}

// D-H1 & D-M1: addressed package global in package-level invariant must be
// refused, and builtin `error` must not be treated as VM-sealed.
func TestBlindDH1DM1AddressedGlobalInvAndOpenErrorIface(t *testing.T) {
	src := `package p

var count int

// @ invariant count == 0
func Leak() *int { return &count }
`
	dir := t.TempDir()
	path := filepath.Join(dir, "p.gno")
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	_, tr, err := translatePackage([]string{path}, false)
	if err != nil {
		t.Fatalf("translatePackage: %v", err)
	}
	if len(tr.errs) == 0 || !strings.Contains(strings.Join(tr.refusals(), "\n"), "addressed package variable count") {
		t.Fatalf("expected addressed package variable invariant refusal, got %v", tr.refusals())
	}

	// D-M1: builtin `error` is an open user-implementable interface, not VM-sealed.
	errObj := tr.ti.pkg.Scope().Parent().Lookup("error")
	if errObj == nil {
		t.Fatal("could not look up universe error type")
	}
	if isVMSealedInterface(errObj.Type()) {
		t.Fatal("builtin error must NOT be treated as VM-sealed")
	}
}

