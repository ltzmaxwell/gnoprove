package main

import (
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// forgetWhy is the comment every opaque forget's exhale line carries.
const forgetWhy = "only private locals keep their facts"

// rePredInhale is the predicate forget T237 adds: the permission given back
// is exactly what the same label saw, never a constant and never wildcard.
var rePredInhale = regexp.MustCompile(`^inhale (forall (.+) :: (\{ .+ \}) )?acc\((\w+)\(([^()]*)\), old\[(\w+)\]\(perm\(\w+\([^()]*\)\)\)\)$`)

// reWideInhale is W3's field forget: a type-wide take-back of exactly the
// permission the same label saw, never a constant and never wildcard (T246 W7).
var reWideInhale = regexp.MustCompile(`^inhale forall (\w+): Ref :: \{ (\w+)\.(\w+) \} acc\((\w+)\.(\w+), old\[(\w+)\]\(perm\((\w+)\.(\w+)\)\)\)$`)

// reWideForget matches W3's type-wide field forget head. Its binder is a
// havoc name (hr0), which no Gno identifier translates to (T326).
var reWideForget = regexp.MustCompile(`(?m)^(?:exhale|inhale) forall h[a-z][0-9]+: Ref :: \{ h[a-z][0-9]+\.`)

// reWideForgetField matches the exhale of one field of a type-wide forget,
// with the indentation the emitted line carries.
func reWideForgetField(field string) *regexp.Regexp {
	return regexp.MustCompile(`(?m)^[ \t]*exhale forall h[a-z][0-9]+: Ref :: \{ h[a-z][0-9]+\.` + regexp.QuoteMeta(field) + ` \}`)
}

var (
	reHeldDecl = regexp.MustCompile(`^var held[0-9]+: Perm$`)
	reHeldDef  = regexp.MustCompile(`^held[0-9]+ := .+$`)
	reHeldUse  = regexp.MustCompile(`^(exhale|inhale) acc\(.+, held[0-9]+\)( //.*)?$`)
)

// isForgetLine: a line belonging to a call's forget block, so a type-wide
// field forget stays in force for the rest of that call only (T246 A235).
// Capture helpers between the wide forgets and the one-hop groups count too.
func isForgetLine(line string) bool {
	switch {
	case line == "":
		return false
	case strings.HasPrefix(line, "label opq_"):
		return true
	case strings.HasPrefix(line, "opq"):
		return true
	case strings.HasPrefix(line, "if ("):
		return true
	case line == "}", line == "} else {", strings.HasPrefix(line, "} else if"):
		return true
	case reHeldDecl.MatchString(line), reHeldDef.MatchString(line), reHeldUse.MatchString(line):
		return true
	case reWideForget.MatchString(line):
		return true
	case strings.HasPrefix(line, "exhale forall opq_"), strings.HasPrefix(line, "inhale forall opq_"):
		return true
	case strings.HasPrefix(line, "exhale (forall"), strings.HasPrefix(line, "inhale (forall"):
		return true
	case strings.HasPrefix(line, "exhale acc(") && strings.Contains(line, forgetWhy):
		return true
	case strings.HasPrefix(line, "inhale "):
		return strings.Contains(line, "old[opq_") || strings.HasPrefix(line, "inhale opqP_")
	}
	return false
}

// nonWideForgetHead starts the one-hop or predicate forget that A3 puts
// after the type-wide field forgets of the same opaque call.
func nonWideForgetHead(line string) bool {
	if strings.HasPrefix(line, "label opq_w") {
		return true
	}
	if reWideInhale.MatchString(line) || reWideForget.MatchString(line) {
		return false
	}
	return strings.HasPrefix(line, "exhale ") && strings.Contains(line, forgetWhy)
}

// TestForgetWellFormed checks every emitted goldens file: every
// inhale acc(LOC, heldN) has an earlier exhale of the same LOC and heldN in
// the same Viper method, and a forget names at most one field hop (R2).
func TestForgetWellFormed(t *testing.T) {
	reInhale := regexp.MustCompile(`inhale acc\((.+), (held[0-9]+)\)`)
	reExhale := regexp.MustCompile(`exhale acc\((.+), (held[0-9]+)\)`)
	scanned, bad := 0, 0
	for _, root := range []string{"testdata", "corpus"} {
		err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() || !(strings.HasSuffix(path, ".vpr") || strings.HasSuffix(path, ".vpr.golden")) {
				return nil
			}
			// Probe files are run.sh's ignored leftovers, not goldens.
			if strings.HasSuffix(path, ".vac.vpr") || strings.HasSuffix(path, ".body.vpr") {
				return nil
			}
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			scanned++
			bad += checkForgetWellFormed(t, path, string(data), reInhale, reExhale)
			return nil
		})
		if err != nil {
			t.Fatalf("walk %s: %v", root, err)
		}
	}
	t.Logf("scanned %d files", scanned)
	if bad > 0 {
		t.Fatalf("%d violations", bad)
	}
}

func checkForgetWellFormed(t *testing.T, path, text string, reInhale, reExhale *regexp.Regexp) int {
	t.Helper()
	lines := strings.Split(text, "\n")
	trim := func(s string) string { return strings.TrimLeft(s, " \t") }
	bad, permOpen, heldOpen := 0, 0, 0
	var stack, hstack []bool
	exhaled := map[string]bool{}
	seenLoc := map[string]bool{}
	// T253: a quantified forget's take-back is a snapshot amount, so the
	// snapshot equality must have been assumed earlier in the method.
	snapped := map[string]bool{}
	// T246 W3: a type-wide field forget disconnects every object's field, so a
	// later deep concrete forget of the same call needs no parent exhaled. It
	// is per call (A235): the next non-forget statement ends the block, and a
	// wide exhale may not follow a one-hop or predicate forget of its call.
	wide, blockNonWide, justAfterInv := false, false, false
	// A deferred call forgets twice, whole both times: once as any call, once
	// for the body's own locals, so its second pass may start wide again.
	deferPass := 0
	reSnapInhale := regexp.MustCompile(`^inhale .*opqP_(opq_l[0-9]+)\([^()]*, [^()]*\) == perm\(`)
	reSnapUse := regexp.MustCompile(`acc\([^()]*opqP_(opq_l[0-9]+)\(`)
	reWideExhale := regexp.MustCompile(`^exhale forall \w+: Ref :: \{ \w+\.\w+ \} acc\(\w+\.\w+, perm\(\w+\.\w+\)\)`)
	for i, raw := range lines {
		line := trim(raw)
		if strings.HasPrefix(line, "method ") || strings.HasPrefix(line, "function ") ||
			strings.HasPrefix(line, "predicate ") {
			exhaled = map[string]bool{} // a re-inhale counts within its own method
			seenLoc = map[string]bool{}
			snapped = map[string]bool{}
			wide, blockNonWide, justAfterInv = false, false, false
			deferPass = 0
		}
		switch {
		case strings.Contains(raw, "// deferred from line"):
			deferPass = 1
		case deferPass == 1 && blockNonWide && strings.HasPrefix(line, "label opq_f"):
			deferPass, blockNonWide = 2, false
		}
		if reWideExhale.MatchString(line) {
			if blockNonWide {
				bad++
				t.Errorf("%s:%d: rule G wide forget after a one-hop or predicate forget: %s", path, i+1, strings.TrimSpace(line))
			}
			if justAfterInv {
				bad++
				t.Errorf("%s:%d: rule G wide forget after invAfter: %s", path, i+1, strings.TrimSpace(line))
			}
			wide = true
		} else if nonWideForgetHead(line) {
			blockNonWide = true
		}
		if !isForgetLine(line) {
			wide, blockNonWide = false, false
		}
		justAfterInv = strings.Contains(line, "every entry re-establishes it")
		if m := reSnapInhale.FindStringSubmatch(line); m != nil {
			snapped[m[1]] = true
		}
		if strings.HasPrefix(line, "exhale ") {
			for _, m := range reSnapUse.FindAllStringSubmatch(line, -1) {
				if !snapped[m[1]] {
					bad++
					t.Errorf("%s:%d: rule E unsnapshotted amount %s: %s", path, i+1, m[1], strings.TrimSpace(line))
				}
			}
		}
		if permOpen > 0 && strings.HasPrefix(line, "inhale ") {
			bad++
			t.Errorf("%s:%d: rule B: %s", path, i+1, strings.TrimSpace(line))
		}
		// T237: a predicate forget returns exactly `old[label](perm(P(...)))`,
		// and is allowed only under the label and exhale of the same instance.
		if m := rePredInhale.FindStringSubmatch(line); m != nil {
			want := "exhale "
			if m[1] != "" {
				want += "forall " + m[2] + " :: " + m[3] + " "
			}
			inst := m[4] + "(" + m[5] + ")"
			want += "acc(" + inst + ", perm(" + inst + "))"
			if i < 2 || trim(lines[i-2]) != "label "+m[6] ||
				!strings.HasPrefix(trim(lines[i-1]), want) {
				bad++
				t.Errorf("%s:%d: rule D predicate forget: %s", path, i+1, strings.TrimSpace(line))
			}
		}
		// T246 W7: a type-wide field forget returns exactly the permission the
		// same label saw, directly after its label and matching exhale.
		if m := reWideInhale.FindStringSubmatch(line); m != nil {
			if m[1] != m[2] || m[1] != m[4] || m[1] != m[7] ||
				m[3] != m[5] || m[3] != m[8] {
				bad++
				t.Errorf("%s:%d: rule F wide forget names differ: %s", path, i+1, strings.TrimSpace(line))
			}
			want := "exhale forall " + m[1] + ": Ref :: { " + m[1] + "." + m[3] + " } " +
				"acc(" + m[1] + "." + m[3] + ", perm(" + m[1] + "." + m[3] + "))"
			if i < 2 || trim(lines[i-2]) != "label "+m[6] ||
				!strings.HasPrefix(trim(lines[i-1]), want) {
				bad++
				t.Errorf("%s:%d: rule F wide forget: %s", path, i+1, strings.TrimSpace(line))
			}
		}
		for _, m := range reExhale.FindAllStringSubmatch(line, -1) {
			if strings.Contains(line, forgetWhy) && heldOpen == 0 && hopsTooDeep(m[1]) &&
				!wide && !hasExhaledParent(m[1], seenLoc) {
				bad++
				t.Errorf("%s:%d: rule C one hop: %s", path, i+1, strings.TrimSpace(line))
			}
			exhaled[m[1]+"\x00"+m[2]] = true
			seenLoc[m[1]] = true
		}
		for _, m := range reInhale.FindAllStringSubmatch(line, -1) {
			if !exhaled[m[1]+"\x00"+m[2]] {
				bad++
				t.Errorf("%s:%d: rule A unpaired inhale: %s", path, i+1, strings.TrimSpace(line))
			}
		}
		firstBrace := true
		for _, ch := range line {
			switch ch {
			case '{':
				p := firstBrace && strings.HasPrefix(line, "if (perm(")
				h := firstBrace && strings.HasPrefix(line, "if (held")
				firstBrace = false
				stack = append(stack, p)
				hstack = append(hstack, h)
				if p {
					permOpen++
				}
				if h {
					heldOpen++
				}
			case '}':
				if n := len(stack); n > 0 {
					if stack[n-1] {
						permOpen--
					}
					stack = stack[:n-1]
				}
				if n := len(hstack); n > 0 {
					if hstack[n-1] {
						heldOpen--
					}
					hstack = hstack[:n-1]
				}
			}
		}
	}
	return bad
}

// hasExhaledParent: a strict prefix of l was given up earlier in the method,
// so the deeper cell's parent is already accounted for (T223 union terms).
func hasExhaledParent(l string, seen map[string]bool) bool {
	for i := strings.LastIndex(l, "."); i > 0; i = strings.LastIndex(l[:i], ".") {
		if seen[l[:i]] {
			return true
		}
	}
	return false
}

// forgetRepr: a path segment that names a value's representation (an ADT
// destructor, slice or map header, environment, concrete array element), not
// a heap cell's field.
func forgetRepr(s string) bool {
	if strings.ContainsAny(s, "[]") {
		return true
	}
	if strings.HasPrefix(s, "slice_") || strings.HasPrefix(s, "map_") {
		return true
	}
	for _, r := range []string{"_v_", "_v", "_args", "_root", "_fields", "_loc", "_table", "_env"} {
		if strings.HasSuffix(s, r) || strings.Contains(s, r+"_") {
			return true
		}
	}
	return false
}

// hopsTooDeep: l has two or more field hops from its local or capture.
func hopsTooDeep(l string) bool {
	if strings.HasPrefix(l, "aloc(") || strings.HasPrefix(l, "globals().") {
		return false
	}
	if strings.Contains(l, "unbox_") {
		// A boxed struct value's content is a pure value copied with the box,
		// not a cell the forget re-aims (T223 interface union).
		return false
	}
	segs := strings.Split(l, ".")
	hops := 0
	for i := 1; i < len(segs); i++ {
		if forgetRepr(segs[i]) {
			continue
		}
		if i == len(segs)-1 && strings.HasPrefix(segs[i], "ptr_") {
			continue // the dereference of the last Ref field
		}
		hops++
	}
	return hops >= 2
}

// TestReprSegNamesTranslatorMakeOnly: reprSeg recognises the names the
// translator builds (slice header, map, array element, closure environment)
// and never a user field, however it ends (A236: a field q_v is a field).
func TestReprSegNamesTranslatorMakeOnly(t *testing.T) {
	for _, s := range []string{"slice_arr", "slice_off", "slice_len", "slice_cap",
		"map_Str_Int", "elem_Ref", "q_ArrH_A[0]", "lit1_env_c", "lit12_env_value",
		"VoteRequest_v_Metadata", "Point_v_x", "W_v_q"} {
		if !reprSeg(s) {
			t.Errorf("reprSeg(%q) = false, want a representation segment", s)
		}
	}
	for _, s := range []string{"q_v", "Out_q_v", "Form_fields", "TxBuilder_args",
		"Event_location", "bptree_BPTree_root"} {
		if reprSeg(s) {
			t.Errorf("reprSeg(%q) = true, want a user field", s)
		}
	}
}

// TestDeepNoParent: a deep location is refused only when no ancestor was
// forgotten; the representation segments between do not count as hops.
func TestDeepNoParent(t *testing.T) {
	if !deepNoParent("o.Out_q_v.In_N", map[string]bool{}) {
		t.Error("two user hops with no parent: want deep")
	}
	if deepNoParent("o.Out_q_v.In_N", map[string]bool{"o.Out_q_v": true}) {
		t.Error("the parent was forgotten: not deep")
	}
	if deepNoParent("s.slice_arr", map[string]bool{}) {
		t.Error("one hop: not deep")
	}
	if deepNoParent("fval.lit1_env_s.Out_q_v.In_N", map[string]bool{"fval.lit1_env_s": true}) {
		t.Error("the environment is an ancestor: not deep")
	}
	if !deepNoParent("led.GovDAO_pss.ProposalsStatuses_BPTree", map[string]bool{}) {
		t.Error("two user hops behind a Ref field: want deep")
	}
}

// TestLoopQuantSpellingsRefused pins the ordinary spellings whose snapshot
// crashed the prover before the loop-quantifier scan was normalized (T254).
func TestLoopQuantSpellingsRefused(t *testing.T) {
	for _, f := range []string{
		"testdata/opq/q254inv.gno",
		"testdata/opq/q254invparen.gno",
		"testdata/opq/q254invparenterm.gno",
		"testdata/opq/q254invcond.gno",
		"testdata/opq/q254invparen2.gno",
		"testdata/opq/q254range.gno",
		"testdata/opq/q254invacc.gno",
		"testdata/opq/q254bare.gno",
		"testdata/opq/q254rangeinv.gno",
		"testdata/opq/q254map.gno",
		"testdata/opq/q254split.gno",
		"testdata/opq/q254splitrange.gno",
		"testdata/opq/q254splitmap.gno",
		"testdata/opq/q254splitacc.gno",
		"testdata/opq/q254splitaccrange.gno",
		"testdata/opq/q254splitaccmap.gno",
		"testdata/opq/q254global.gno",
		"testdata/opq/q254alocsp.gno",
		"testdata/opq/q254elemsp.gno",
		"testdata/opq/q254reqonly.gno",
	} {
		_, tr, err := translatePackage([]string{f}, false)
		if err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		found := false
		for _, r := range tr.refusals() {
			if strings.Contains(r, "inside a loop with a quantified invariant") {
				found = true
			}
		}
		if !found {
			t.Errorf("%s: no loop-quantifier refusal: %v", f, tr.refusals())
		}
	}
	// The same loop without an opaque call is not over-refused: the rule is
	// about a forget inside such a loop, not the loop itself.
	if _, tr, err := translatePackage([]string{"testdata/opq/q254loopok.gno"}, false); err != nil {
		t.Fatalf("q254loopok: %v", err)
	} else if got := tr.refusals(); len(got) != 0 {
		t.Errorf("q254loopok: over-refused: %v", got)
	}
	// A map range whose invariant carries only acc(m) has no quantified
	// element permission in scope, so it must still translate (T254 fix3).
	if _, tr, err := translatePackage([]string{"testdata/maps.gno"}, false); err != nil {
		t.Fatalf("maps: %v", err)
	} else if got := tr.refusals(); len(got) != 0 {
		t.Errorf("maps: over-refused: %v", got)
	}
}

// --- re-exam (Claude) witnesses, uncommitted ---

func reexamForgetTranslate(t *testing.T, name, src string) (string, []string) {
	t.Helper()
	p := filepath.Join(t.TempDir(), name+".gno")
	if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	vpr, tr, err := translatePackage([]string{p}, false)
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	return vpr, tr.refusals()
}

func reexamForgetProve(t *testing.T, name, vpr string) string {
	t.Helper()
	requireProver(t)
	if exec.Command("docker", "image", "inspect", image).Run() != nil {
		t.Skip("no docker image")
	}
	vp := filepath.Join(t.TempDir(), name+".vpr")
	if err := os.WriteFile(vp, []byte(vpr), 0o644); err != nil {
		t.Fatal(err)
	}
	old := noCache
	noCache = true
	defer func() { noCache = old }()
	return backendRun(vp, "").text
}

func reexamForgets(t *testing.T, vpr string) {
	for _, l := range strings.Split(vpr, "\n") {
		if strings.Contains(l, "elem_") && (strings.Contains(l, "exhale") || strings.Contains(l, "inhale")) {
			t.Logf("  %s", strings.TrimSpace(l))
		}
	}
}

// snapInWhile reports an opqP_ snapshot line that sits inside a while body.
func snapInWhile(vpr string) []string {
	var bad []string
	depth, whileAt := 0, []int{}
	pendingWhile := false
	for _, raw := range strings.Split(vpr, "\n") {
		l := strings.TrimSpace(raw)
		if strings.HasPrefix(l, "while (") || strings.HasPrefix(l, "while(") {
			pendingWhile = true
		}
		if strings.Contains(l, "opqP_") && len(whileAt) > 0 && !strings.HasPrefix(l, "function ") && !strings.HasPrefix(l, "axiom") {
			bad = append(bad, l)
		}
		for _, c := range l {
			switch c {
			case '{':
				depth++
				if pendingWhile {
					whileAt = append(whileAt, depth)
					pendingWhile = false
				}
			case '}':
				if len(whileAt) > 0 && whileAt[len(whileAt)-1] == depth {
					whileAt = whileAt[:len(whileAt)-1]
				}
				depth--
			}
		}
	}
	return bad
}

const reexamHdr = `// @raw requires acc(s.slice_arr, 1/4) && acc(s.slice_off, 1/4) && acc(s.slice_len, 1/4) && acc(s.slice_cap, 1/4)
// @raw requires (forall q: Int :: 0 <= q && q < s.slice_len ==> acc(aloc(s.slice_arr, s.slice_off + q).elem_Int))
// @ requires 0 <= n
`
const reexamInv = `	// @raw invariant acc(s.slice_arr, 1/4) && acc(s.slice_off, 1/4) && acc(s.slice_len, 1/4) && acc(s.slice_cap, 1/4)
	// @raw invariant forall q: Int :: 0 <= q && q < s.slice_len ==> acc(aloc(s.slice_arr, s.slice_off + q).elem_Int)
`

// Loop shapes where a quantified forget could sit inside a while body.
func TestReexamLoopShapes(t *testing.T) {
	cases := map[string]string{
		"cond": reexamHdr + `func F(s []int, cb func() bool, n int) int {
	i := 0
` + reexamInv + `	for cb() {
		i++
	}
	return s[0]
}
`,
		"post": reexamHdr + `func F(s []int, cb func() int, n int) int {
` + reexamInv + `	for i := 0; i < n; i += cb() {
	}
	return s[0]
}
`,
		"nested": reexamHdr + `func F(s []int, cb func(), n int) int {
` + reexamInv + `	for i := 0; i < n; i++ {
` + reexamInv + `		for j := 0; j < n; j++ {
			cb()
		}
	}
	return s[0]
}
`,
		"labelcont": reexamHdr + `func F(s []int, cb func(), n int) int {
` + reexamInv + `outer:
	for i := 0; i < n; i++ {
		if i == 1 {
			continue outer
		}
		cb()
	}
	return s[0]
}
`,
		"switchin": reexamHdr + `func F(s []int, cb func(), n int) int {
` + reexamInv + `	for i := 0; i < n; i++ {
		switch i {
		case 0:
			cb()
		default:
		}
	}
	return s[0]
}
`,
		"rangeslice": reexamHdr + `func F(s []int, cb func(), n int) int {
	t := []int{1, 2, 3}
` + reexamInv + `	for range t {
		cb()
	}
	return s[0]
}
`,
		"rangemap": reexamHdr + `func F(s []int, cb func(), n int, m map[string]int) int {
` + reexamInv + `	for range m {
		cb()
	}
	return s[0]
}
`,
		"goto": reexamHdr + `func F(s []int, cb func(), n int) int {
	i := 0
L:
	if i < n {
		cb()
		i++
		goto L
	}
	return s[0]
}
`,
		"closureinloop": reexamHdr + `func F(s []int, cb func(), n int) int {
` + reexamInv + `	for i := 0; i < n; i++ {
		g := func() { cb() }
		g()
	}
	return s[0]
}
`,
		"methodvalue": reexamHdr + `type I interface{ M() }

func F(s []int, x I, n int) int {
` + reexamInv + `	for i := 0; i < n; i++ {
		x.M()
	}
	return s[0]
}
`,
		"deferinloop": reexamHdr + `func F(s []int, cb func(), n int) int {
` + reexamInv + `	for i := 0; i < n; i++ {
		defer cb()
	}
	return s[0]
}
`,
	}
	for name, body := range cases {
		vpr, refs := reexamForgetTranslate(t, "lp_"+name, "package lp\n\n"+body)
		loopRef := false
		for _, r := range refs {
			if strings.Contains(r, "inside a loop with a quantified invariant") {
				loopRef = true
			}
		}
		bad := snapInWhile(vpr)
		t.Logf("%s: loopRefusal=%v snapInWhile=%d refusals=%v", name, loopRef, len(bad), refs)
		if len(refs) == 0 && len(bad) > 0 {
			t.Errorf("%s: snapshot inside while, not refused: %s", name, bad[0])
		}
	}
}

// A goto cycle: no while, so no loop refusal. VM F(s, cb, 1) returns 5.
const reexamGoto = `package lg

// @raw requires acc(s.slice_arr, 1/4) && acc(s.slice_off, 1/4) && acc(s.slice_len, 1/4) && acc(s.slice_cap, 1/4)
// @raw requires (forall q: Int :: 0 <= q && q < s.slice_len ==> acc(aloc(s.slice_arr, s.slice_off + q).elem_Int))
// @raw requires 0 < s.slice_len && aloc(s.slice_arr, s.slice_off).elem_Int == 1
// @ requires 0 <= n
// @ ensures res0 == 1
func F(s []int, cb func(), n int) int {
	i := 0
L:
	if i < n {
		cb()
		i++
		goto L
	}
	return s[0]
}

func main() {
	s := []int{1, 2}
	println(F(s, func() { s[0] = 5 }, 1))
}
`

func TestReexamGoto(t *testing.T) {
	vpr, refs := reexamForgetTranslate(t, "lg", reexamGoto)
	t.Logf("refusals: %v", refs)
	if len(refs) > 0 {
		return
	}
	ls := strings.Split(vpr, "\n")
	in := false
	for i, l := range ls {
		if strings.HasPrefix(l, "method F(") {
			in = true
		}
		if in && (strings.Contains(l, "goto") || strings.Contains(l, "label") || strings.Contains(l, "opqP_") || strings.Contains(l, "res0 :=")) {
			t.Logf("%d: %s", i+1, l)
		}
		if in && l == "}" {
			break
		}
	}
	if !wantProver() {
		return
	}
	out := reexamForgetProve(t, "lg", vpr)
	t.Logf("backend: %s", out)
	if strings.Contains(out, "successfully") {
		t.Errorf("UNSOUND: goto-cycle F verified res0 == 1, VM returns 5")
	}
}

// Non-opaque dynamic call (passes its own function H): only the re-entry
// forget runs. VM: main sets G0 = s; Apply(H) writes G0[0] = 5; F returns 5.
const reexamAlias2 = `package rb

var G0 []int

func H() {
	G0[0] = 5
}

// @ ensures true
func Apply(f func()) {
	f()
}

// @raw requires acc(a.slice_arr, 1/4) && acc(a.slice_off, 1/4) && acc(a.slice_len, 1/4) && acc(a.slice_cap, 1/4)
// @raw requires acc(b.slice_arr, 1/4) && acc(b.slice_off, 1/4) && acc(b.slice_len, 1/4) && acc(b.slice_cap, 1/4)
// @raw requires a.slice_arr == b.slice_arr && a.slice_off == b.slice_off && a.slice_len == b.slice_len && 0 < a.slice_len
// @raw requires (forall q: Int :: a.slice_off <= q && q < a.slice_off + a.slice_len ==> acc(aloc(a.slice_arr, q).elem_Int, 1/2))
// @raw requires (forall q: Int :: b.slice_off <= q && q < b.slice_off + b.slice_len ==> acc(aloc(b.slice_arr, q).elem_Int, 1/2))
// @raw requires aloc(a.slice_arr, a.slice_off).elem_Int == 1
// @ ensures res0 == 1
func F(a []int, b []int) int {
	Apply(H)
	return a[0]
}

func main() {
	s := []int{1, 2}
	G0 = s
	println(F(s, s))
}
`

func TestReexamAliasReentry(t *testing.T) {
	vpr, refs := reexamForgetTranslate(t, "rb", reexamAlias2)
	t.Logf("refusals: %v", refs)
	ls := strings.Split(vpr, "\n")
	in := false
	for i, l := range ls {
		if strings.HasPrefix(l, "method F(") {
			in = true
		}
		if in && (strings.Contains(l, "elem_Int") || strings.Contains(l, "Apply") || strings.Contains(l, "reentry") || strings.Contains(l, "res0")) {
			t.Logf("%d: %s", i+1, l)
		}
		if in && l == "}" {
			break
		}
	}
	if !wantProver() {
		return
	}
	out := reexamForgetProve(t, "rb", vpr)
	t.Logf("backend: %s", out)
	if !strings.Contains(out, "errors") || !strings.Contains(out, "rb.vpr@") {
		t.Logf("NOTE: check whether F verified")
	}
}

// K is a contracted local function that calls a hook: F's call to K is
// dynamic but may not be opaque. VM: Hook writes G0[0] = 5 (G0 aliases s).
const reexamAlias3 = `package rc

var Hook func()

// @ ensures true
func K() {
	if Hook != nil {
		Hook()
	}
}

// @raw requires acc(a.slice_arr, 1/4) && acc(a.slice_off, 1/4) && acc(a.slice_len, 1/4) && acc(a.slice_cap, 1/4)
// @raw requires acc(b.slice_arr, 1/4) && acc(b.slice_off, 1/4) && acc(b.slice_len, 1/4) && acc(b.slice_cap, 1/4)
// @raw requires a.slice_arr == b.slice_arr && a.slice_off == b.slice_off && a.slice_len == b.slice_len && 0 < a.slice_len
// @raw requires (forall q: Int :: a.slice_off <= q && q < a.slice_off + a.slice_len ==> acc(aloc(a.slice_arr, q).elem_Int, 1/2))
// @raw requires (forall q: Int :: b.slice_off <= q && q < b.slice_off + b.slice_len ==> acc(aloc(b.slice_arr, q).elem_Int, 1/2))
// @raw requires aloc(a.slice_arr, a.slice_off).elem_Int == 1
// @ ensures res0 == 1
func F(a []int, b []int) int {
	K()
	return a[0]
}

func main() {
	s := []int{1, 2}
	Hook = func() { s[0] = 5 }
	println(F(s, s))
}
`

func TestReexamAliasDynamic(t *testing.T) {
	vpr, refs := reexamForgetTranslate(t, "rc", reexamAlias3)
	t.Logf("refusals: %v", refs)
	ls := strings.Split(vpr, "\n")
	in := false
	for i, l := range ls {
		if strings.HasPrefix(l, "method F(") {
			in = true
		}
		if in && (strings.Contains(l, "elem_Int") || strings.Contains(l, "K(") || strings.Contains(l, "reentry") || strings.Contains(l, "res0")) {
			t.Logf("%d: %s", i+1, l)
		}
		if in && l == "}" {
			break
		}
	}
	if !wantProver() {
		return
	}
	out := reexamForgetProve(t, "rc", vpr)
	t.Logf("backend: %s", out)
}

// Two explicit-1/2 element terms over one aliased array: VM F(s,s,cb) returns 5.
const reexamAlias = `package ra

// @raw requires acc(a.slice_arr, 1/4) && acc(a.slice_off, 1/4) && acc(a.slice_len, 1/4) && acc(a.slice_cap, 1/4)
// @raw requires acc(b.slice_arr, 1/4) && acc(b.slice_off, 1/4) && acc(b.slice_len, 1/4) && acc(b.slice_cap, 1/4)
// @raw requires a.slice_arr == b.slice_arr && a.slice_off == b.slice_off && a.slice_len == b.slice_len && 0 < a.slice_len
// @raw requires (forall q: Int :: a.slice_off <= q && q < a.slice_off + a.slice_len ==> acc(aloc(a.slice_arr, q).elem_Int, 1/2))
// @raw requires (forall q: Int :: b.slice_off <= q && q < b.slice_off + b.slice_len ==> acc(aloc(b.slice_arr, q).elem_Int, 1/2))
// @raw requires aloc(a.slice_arr, a.slice_off).elem_Int == 1
// @ ensures res0 == 1
func F(a []int, b []int, cb func()) int {
	cb()
	return a[0]
}

func main() {
	s := []int{1, 2}
	println(F(s, s, func() { s[0] = 5 }))
}
`

func TestReexamAliasExplicit(t *testing.T) {
	vpr, refs := reexamForgetTranslate(t, "ra", reexamAlias)
	t.Logf("refusals: %v", refs)
	reexamForgets(t, vpr)
	if len(refs) > 0 {
		return
	}
	if !wantProver() {
		ls := strings.Split(vpr, "\n")
		for i := 340; i < 420 && i < len(ls); i++ {
			t.Logf("%d: %s", i+1, ls[i])
		}
		return
	}
	out := reexamForgetProve(t, "ra", vpr)
	t.Logf("backend: %s", out)
	if strings.Contains(out, "successfully") {
		t.Errorf("UNSOUND: F verified res0 == 1, VM returns 5")
	}
}
