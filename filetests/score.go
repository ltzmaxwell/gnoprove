package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// verdict is gnoprove's answer for one -realms directory: TRANSLATED (no
// prover run), REFUSED, FAILED-WRITE, FAILED (a failure not at a write
// check), FAULT (the backend gave no verdict) or VERIFIES.
type verdict struct {
	class, msg string
	own        bool   // a refusal of the realm model's (not an unrelated gap)
	refusal    string // the first refusal, whatever the class: what -ci compares
	cut        string // the first CUT conversion site reported for this realm
	stamp      bool   // any stamp-related failure, though not the first one (T108)
	assertion  string // the first dynamic-type assertion failure (typeOf)
	bankerFn   string // the function of the first banker: failure, wherever it sat
}

var illTyped = regexp.MustCompile(`undeclared|type error|expected type|consistency error|Parse error`)

// realmInMsg: a realm path in an expected error; the panic names the realm
// its code runs in ("... from gno.land/r/..."), or cites an imported realm.
var realmInMsg = regexp.MustCompile(`gno\.land/r/[A-Za-z0-9_.]+(?:/[A-Za-z0-9_.]+)*`)

// otherRealm: the imported realm named by the panic, the "from" realm when
// there is one (else the first realm path).
func otherRealm(msg string) string {
	if m := regexp.MustCompile(` from (` + realmInMsg.String() + `)`).FindStringSubmatch(msg); m != nil {
		return m[1]
	}
	return realmInMsg.FindString(msg)
}

var errLineRe = regexp.MustCompile(`^(\S+\.gno):(\d+): (.*)$`)

// inFnRe: the Gno function a mapped backend failure names, `: in <fn>: `.
var inFnRe = regexp.MustCompile(`: in ([A-Za-z0-9_.]+): `)
var diagLineRe = regexp.MustCompile(`: in [^:]+: \[\s*\d+\] `)

// cutRe is a CUT line the realm model reports (a conversion path it drops).
var cutRe = regexp.MustCompile(`^CUT conversion at (\S+\.gno):(\d+)`)

// ownRefusal: the refusals the realm model makes by name (language.md).
var ownRefusal = regexp.MustCompile(`left the realm|borrow rule|readonly|realm value|declared by the realm|immutable|cur-call|allocates|re-enter|external realm|method expression|constructing a value of|writes the frozen state`)

func readVerdict(base string, full bool) verdict {
	outB, _ := os.ReadFile(base + ".out")
	errB, _ := os.ReadFile(base + ".err")
	return readVerdictText(string(outB), string(errB), full)
}

// readVerdictText is readVerdict over the text of a run, or of one realm of it.
func readVerdictText(out, errs string, full bool) verdict {
	realms := strings.Count(out, "== realm ")
	var ref *verdict
	refused := map[string]bool{}
	for _, l := range strings.Split(errs, "\n") {
		if m := errLineRe.FindStringSubmatch(l); m != nil {
			refused[m[1]] = true
			if ref == nil {
				msg := clean(m[3])
				ref = &verdict{"REFUSED", fmt.Sprintf("%s:%s: %s", short(m[1]), m[2], msg), ownRefusal.MatchString(msg), "", "", false, "", ""}
			}
		}
	}
	if realms == 0 {
		m := clean(firstLine(errs))
		return verdict{"REFUSED", m, false, m, "", false, "", ""}
	}
	if ref != nil && realms > 1 {
		ref.msg += fmt.Sprintf(" (%d of %d realms refused)", len(refused), realms)
	}
	v := verdictOf(out, ref, full)
	if m := cutRe.FindStringSubmatch(out); m != nil {
		v.cut = m[1] + ":" + m[2]
	}
	if ref != nil {
		v.refusal = ref.msg
	}
	return v
}

func verdictOf(out string, ref *verdict, full bool) verdict {
	if !full {
		if ref != nil {
			return *ref
		}
		return verdict{"TRANSLATED", "", false, "", "", false, "", ""}
	}
	// a multi-realm directory (a txtar) keeps the failures of the realms that translated
	var writes, others []string
	stamp := false
	assertion := ""
	bankerFn := ""
	for _, l := range strings.Split(out, "\n") {
		if (!strings.Contains(l, ".vpr@") && !diagLineRe.MatchString(l)) || strings.Contains(l, "warning") {
			continue
		}
		if i := strings.Index(l, ": in "); i >= 0 {
			l = short(l[:i]) + l[i:]
		}
		// A stamp assertion (rlm(...) == ...) is a write check too: the
		// callee's inferred owned(o) at a call, or the check inside an
		// imported realm's body (T108); a write check that fails for want of
		// permission never evaluated rlm(o) == ctx, and the /p/-call write
		// check carries its own message (T107c).
		if strings.Contains(l, "might not hold") &&
			(strings.Contains(l, "(the VM panics here:") || strings.Contains(l, "rlm(") || strings.Contains(l, "may write its argument")) {
			writes = append(writes, clean(l))
			stamp = true
		} else {
			others = append(others, clean(l))
		}
		// A dynamic-type assertion that fails before the write it feeds
		// keeps the write check unreachable (crossrealm25a).
		if assertion == "" && strings.Contains(l, "might not hold") && strings.Contains(l, "typeOf(") {
			assertion = clean(l)
		}
		// A banker check the VM raises in an imported realm's code: the
		// function it failed in matters, not whether another failure came
		// first (T124 own:banker).
		if bankerFn == "" && strings.Contains(l, "banker:") {
			if m := inFnRe.FindStringSubmatch(l); m != nil {
				bankerFn = m[1]
			} else {
				bankerFn = "?"
			}
		}
	}
	faulty := strings.Contains(out, "backend timed out") || strings.Contains(out, "backend crashed") ||
		strings.Contains(out, "refused by the backend") || strings.Contains(out, "backend exited 0 with no verdict")
	switch {
	case len(writes) > 0:
		return verdict{"FAILED-WRITE", writes[0], false, "", "", true, assertion, bankerFn}
	case ref != nil:
		return *ref
	case faulty:
		return verdict{"FAULT", clean(faultLine(out)), false, "", "", stamp, assertion, bankerFn}
	case len(others) > 0:
		return verdict{"FAILED", others[0], false, "", "", stamp, assertion, bankerFn}
	case strings.Contains(out, "NOTHING VERIFIED"):
		return verdict{"FAULT", "NOTHING VERIFIED: no function translated", false, "", "", false, assertion, bankerFn}
	}
	return verdict{"VERIFIES", "", false, "", "", false, assertion, bankerFn}
}

func faultLine(out string) string {
	for _, l := range strings.Split(out, "\n") {
		if strings.Contains(l, "backend") {
			return l
		}
	}
	return ""
}

var tmpRe = regexp.MustCompile(`\S*/(f|d|t)/([^/\s]+)/`)

// short drops the work directory from a path.
func short(p string) string { return tmpRe.ReplaceAllString(p, "") }

func clean(s string) string {
	s = tmpRe.ReplaceAllString(s, "")
	s = strings.Join(strings.Fields(s), " ")
	if len(s) > 220 {
		s = s[:220] + "..."
	}
	return s
}

// loopholeFiles are the tests whose own comments call borrow rule #2 open:
// the VM lets their write pass, and the model follows the spec.
var loopholeFiles = map[string]bool{}

// loadLoopholes reads filetests/loopholes.txt (or loopholes.txt when run
// from that directory); each row is a file, a summary and a quoted phrase.
func loadLoopholes(path string) error {
	for _, p := range []string{path, filepath.Base(path)} {
		b, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		for _, l := range strings.Split(string(b), "\n") {
			if f := strings.Fields(l); len(f) > 0 && !strings.HasPrefix(f[0], "#") {
				loopholeFiles[filepath.Base(f[0])] = true
			}
		}
		return nil
	}
	return fmt.Errorf("loopholes: neither %s nor %s", path, filepath.Base(path))
}

// scoreNamed adds the loophole class to scoreRow: a known-open VM loophole's
// failing write is OTHER, never DISAGREE and never AGREE.
func scoreNamed(name, kind, msg string, v verdict) (string, string) {
	if v.class == "FAILED-WRITE" && loopholeFiles[filepath.Base(name)] {
		return "OTHER", "known-open VM loophole (the model follows the spec)"
	}
	return scoreRow(kind, msg, v)
}

// scoreRow: AGREE, DISAGREE or OTHER, with the reason.
func scoreRow(kind, msg string, v verdict) (string, string) {
	own := strings.HasPrefix(kind, "own:")
	switch {
	case kind == "err":
		return "OTHER", "the expected error is not an ownership check"
	case strings.HasPrefix(kind, "own:cross") && realmInMsg.MatchString(msg) && !(v.class == "REFUSED" && v.own):
		return "OTHER", fmt.Sprintf("the VM's error is raised in another realm's code (imported %s), not in the realm under proof", otherRealm(msg))
	case own && strings.HasPrefix(kind, "own:cross") && v.class == "FAILED" && strings.Contains(v.msg, "cross: r must be"):
		return "AGREE", ""
	case v.class == "REFUSED" && !v.own:
		return "OTHER", "refused for a reason outside the realm model"
	case v.class == "FAULT":
		return "OTHER", "the backend gave no verdict"
	case v.class == "FAILED" && illTyped.MatchString(v.msg):
		return "OTHER", "the backend rejects the Viper as ill-typed (a tool fault, not a verdict)"
	case own && strings.HasPrefix(kind, "own:banker") && v.class == "FAILED" && strings.Contains(v.msg, "banker:"):
		return "AGREE", ""
	case v.class == "FAILED":
		return "OTHER", "the backend fails elsewhere, not at a write check (wants specs, or a permission the model lacks)"
	case own && v.class == "REFUSED", own && v.class == "FAILED-WRITE":
		return "AGREE", ""
	case strings.HasPrefix(kind, "own:conversion") && v.cut != "":
		// The model cut the path at the conversion and said where: the VM
		// panics on that very conversion (§8.1).
		return "AGREE", ""
	case own:
		return "DISAGREE", "soundness candidate: the VM panics on ownership, the tool reports no failing write"
	case v.class == "FAILED-WRITE":
		return "DISAGREE", "over-strict candidate: a write check fails where the VM runs to its output"
	case v.class == "REFUSED":
		return "DISAGREE", "over-strict candidate: a realm-model refusal where the VM runs to its output"
	}
	return "AGREE", ""
}

type scored struct {
	entry
	v           verdict
	score, why  string
	depFailures []string
}

func loadManifest(work string) ([]entry, map[string]string, error) {
	b, err := os.ReadFile(work + "/manifest.tsv")
	if err != nil {
		return nil, nil, err
	}
	var es []entry
	for _, l := range strings.Split(strings.TrimRight(string(b), "\n"), "\n") {
		f := strings.Split(l, "\t")
		if len(f) != 5 {
			return nil, nil, fmt.Errorf("manifest: bad line %q", l)
		}
		es = append(es, entry{f[0], under(work, f[1]), f[2], f[3], f[4]})
	}
	deps := map[string]string{}
	db, _ := os.ReadFile(work + "/deps.tsv")
	for _, l := range strings.Split(strings.TrimRight(string(db), "\n"), "\n") {
		if f := strings.Split(l, "\t"); len(f) == 2 {
			deps[f[0]] = under(work, f[1])
		}
	}
	return es, deps, nil
}

var realmMarkerRe = regexp.MustCompile(`^== realm \S+ \((.+)\)$`)

// txtarRealm is one realm file of a txtar's flattened -realms directory.
type txtarRealm struct {
	pkg, file string
}

// txtarRealms reads the package path and file of each realm of a txtar.
func txtarRealms(dir string) []txtarRealm {
	fs, _ := filepath.Glob(filepath.Join(dir, "*.gno"))
	var out []txtarRealm
	for _, p := range fs {
		src, _ := os.ReadFile(p)
		pkg := ""
		for _, l := range strings.Split(string(src), "\n") {
			if v, ok := strings.CutPrefix(l, "// PKGPATH:"); ok {
				pkg = strings.TrimSpace(v)
				break
			}
		}
		out = append(out, txtarRealm{pkg, p})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].pkg < out[j].pkg })
	return out
}

// realmSections splits a run's stdout at its `== realm` markers.
func realmSections(out string) map[string]string {
	sec := map[string]string{}
	var cur string
	var b strings.Builder
	flush := func() {
		if cur != "" {
			sec[cur] = b.String()
		}
	}
	for _, l := range strings.Split(out, "\n") {
		if m := realmMarkerRe.FindStringSubmatch(l); m != nil {
			flush()
			cur, b = m[1], strings.Builder{}
			b.WriteString(l + "\n")
			continue
		}
		if cur != "" {
			b.WriteString(l + "\n")
		}
	}
	flush()
	return sec
}

// errsFor keeps the refusal lines a realm's file owns.
func errsFor(errs, file string) string {
	var b strings.Builder
	for _, l := range strings.Split(errs, "\n") {
		if strings.HasPrefix(l, file+":") {
			b.WriteString(l + "\n")
		}
	}
	return b.String()
}

var blameRe = regexp.MustCompile(`([A-Za-z0-9_.\-]+\.gno):(\d+)`)

// blameAdjust: where the filetest's expected error names a line, a failing
// write check agrees only at that same line.
func blameAdjust(kind, want string, v verdict, score, why string) (string, string) {
	if v.class != "FAILED-WRITE" || !strings.HasPrefix(kind, "own:") || want == "" {
		return score, why
	}
	w := blameRe.FindStringSubmatch(want)
	if w == nil {
		return score, why
	}
	got := blameRe.FindStringSubmatch(v.msg)
	switch {
	case got != nil && got[1] == w[1] && got[2] == w[2]:
		return "AGREE", ""
	case got == nil:
		return "DISAGREE", fmt.Sprintf("the VM blames %s:%s; the write check names no line", w[1], w[2])
	}
	return "DISAGREE", fmt.Sprintf("the VM blames %s:%s, the write check %s:%s", w[1], w[2], got[1], got[2])
}

// depFail is what one imported realm contributes to depAdjust's T108 rule.
type depFail struct {
	path     string // package path, shortened for display
	class    string // FAILED-WRITE, FAILED or REFUSED
	refused  string // REFUSED: the refusal reason
	first    string // FAILED: the realm's first failure, already cleaned
	bankerFn string // FAILED: the first banker: failure's function (T124)
}

// firstFailure80 is the first-failure fragment of the T108 OTHER reason.
func firstFailure80(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if len(s) > 80 {
		s = s[:80]
	}
	return s
}

// depAdjust: an own-* row whose realm verifies, while an imported realm
// fails. When the imported realm reaches the expected rule there -- a write
// check, or a banker: failure for own:banker -- the row agrees (T108/T124).
// When it fails first somewhere unrelated, the expected rule is unreachable,
// so the row is OTHER, never a finding (T108, generalized for any first
// failure, not only a type assertion). A refused imported realm checks
// nothing, so the row is OTHER. A row whose expected message names a line is
// left to blameAdjust, which wants the line.
func depAdjust(kind, msg string, v verdict, deps []depFail, score, why string) (string, string) {
	if !strings.HasPrefix(kind, "own:") || v.class != "VERIFIES" || blameRe.MatchString(msg) {
		return score, why
	}
	for _, d := range deps {
		if d.class == "REFUSED" {
			return "OTHER", fmt.Sprintf("the imported realm %s is refused (%s)", d.path, d.refused)
		}
	}
	// The expected rule was reached in an imported realm's code.
	for _, d := range deps {
		if d.class == "FAILED-WRITE" {
			return "AGREE", "the failing write is in an imported realm's code"
		}
	}
	if strings.HasPrefix(kind, "own:banker") {
		for _, d := range deps {
			if d.bankerFn != "" {
				return "AGREE", fmt.Sprintf("the failing banker check is in an imported realm's code (in %s)", d.bankerFn)
			}
		}
	}
	// No imported realm reached the expected rule: its first failure is
	// elsewhere.
	for _, d := range deps {
		if d.class == "FAILED" {
			return "OTHER", fmt.Sprintf("the imported realm %s fails first elsewhere: %s", d.path, firstFailure80(d.first))
		}
	}
	return score, why
}

// realmExpect is one expected ownership message, attached to its realm.
type realmExpect struct{ kind, msg, fn string }

// expectedByRealm attaches each expected ownership message to the realm it
// names: the realm (and function) a `!` command of the txtar calls when the
// expectation was recorded there, else a file position, else the last
// package path, else the run script.
func expectedByRealm(realms []txtarRealm, msg string) map[string][]realmExpect {
	out := map[string][]realmExpect{}
	for _, m := range strings.Split(msg, " | ") {
		fn := ""
		if pkg, f, text, ok := decodeExpect(m); ok {
			m, fn = text, f
			if pkg != "" {
				out[pkg] = append(out[pkg], realmExpect{ownership(m), m, fn})
				continue
			}
		}
		k := ownership(m)
		if k == "" {
			continue
		}
		target := ""
		if ms := blameRe.FindStringSubmatch(m); ms != nil {
			base := filepath.Base(ms[1])
			for _, r := range realms {
				if filepath.Base(r.file) == base || strings.HasSuffix(filepath.Base(r.file), "__"+base) {
					target = r.pkg
					break
				}
			}
		}
		if target == "" {
			best := -1
			for _, r := range realms {
				if i := strings.LastIndex(m, r.pkg); r.pkg != "" && i > best {
					best, target = i, r.pkg
				}
			}
		}
		if target == "" {
			for _, r := range realms {
				if strings.Contains(r.pkg, "/run/") {
					target = r.pkg
				}
			}
		}
		if target == "" && len(realms) > 0 {
			target = realms[0].pkg
		}
		if target != "" {
			out[target] = append(out[target], realmExpect{k, m, fn})
		}
	}
	return out
}

// scoreTxtar scores one row per realm file of a txtar; only the realm a
// message names expects its kind, the others expect a clean run.
func scoreTxtar(e entry, full bool) []scored {
	realms := txtarRealms(e.Dir)
	outB, _ := os.ReadFile(e.Dir + ".out")
	errB, _ := os.ReadFile(e.Dir + ".err")
	out, errs := string(outB), string(errB)
	secs := realmSections(out)
	want := expectedByRealm(realms, e.Msg)
	var rs []scored
	for _, r := range realms {
		kind, msg := "ok", ""
		if es := want[r.pkg]; len(es) > 0 {
			var kinds, msgs []string
			for _, x := range es {
				if !contains(kinds, x.kind) {
					kinds = append(kinds, x.kind)
				}
				if !contains(msgs, x.msg) {
					msgs = append(msgs, x.msg)
				}
			}
			kind, msg = "own:"+strings.Join(kinds, "+"), strings.Join(msgs, " | ")
		}
		text := secs[r.file]
		v := readVerdictText(text, errsFor(errs, r.file), full)
		if text == "" && v.class == "REFUSED" && v.msg == "" {
			v = verdict{"REFUSED", "the realm produced no output", false, "", "", false, "", ""}
		}
		s, why := scoreNamed(e.Name+":"+r.pkg, kind, msg, v)
		s, why = blameAdjust(kind, msg, v, s, why)
		rs = append(rs, scored{entry: entry{Name: e.Name + ":" + r.pkg, Dir: e.Dir, Kind: kind, Msg: msg}, v: v, score: s, why: why})
	}
	return txtarSetAdjust(rs)
}

// txtarSetAdjust applies T108's set rule inside one txtar: a write the VM
// raises while running one realm's code can be reproduced by a write check
// in any realm of the set. The row that expects the write then agrees, and
// an ok row whose only failure is that same check stays AGREE (T121: alice
// runs the closure, but the authority is the realm that created it).
func txtarSetAdjust(rs []scored) []scored {
	exp := -1
	for i, r := range rs {
		if strings.Contains(r.Kind, "write") {
			exp = i
			break
		}
	}
	if exp < 0 || rs[exp].Msg == "" {
		return rs
	}
	blame := blameRe.FindStringSubmatch(rs[exp].Msg)
	atBlame := func(v verdict) bool {
		if blame == nil {
			return true
		}
		got := blameRe.FindStringSubmatch(v.msg)
		return got != nil && got[1] == blame[1] && got[2] == blame[2]
	}
	failing := false
	refusedSib := -1
	for i, r := range rs {
		if i != exp && r.v.class == "FAILED-WRITE" && atBlame(r.v) {
			failing = true
			break
		}
		if i != exp && r.v.class == "REFUSED" && refusedSib < 0 {
			refusedSib = i
		}
	}
	if rs[exp].v.class == "VERIFIES" && failing {
		rs[exp].score = "AGREE"
		rs[exp].why = "the failing write is in another realm of the set: the write runs under this realm but the authority is the realm that created the closure"
	} else if rs[exp].v.class == "VERIFIES" && refusedSib >= 0 {
		rs[exp].score = "OTHER"
		rs[exp].why = "another realm of the set (" + realmOf(rs[refusedSib].Name) + ") is refused (" + rs[refusedSib].v.msg + ")"
	}
	for i := range rs {
		if i == exp || rs[i].Kind != "ok" || rs[i].v.class != "FAILED-WRITE" || !atBlame(rs[i].v) {
			continue
		}
		rs[i].score = "AGREE"
		rs[i].why = "the failing write is the set's expected write, attributed to " + realmOf(rs[exp].Name)
	}
	return rs
}

// realmOf is the realm part of a txtar row name (name:pkgpath).
func realmOf(name string) string {
	if i := strings.LastIndex(name, ":"); i >= 0 {
		return name[i+1:]
	}
	return name
}

func scoreAll(work string, full bool) ([]scored, map[string]verdict, error) {
	es, deps, err := loadManifest(work)
	if err != nil {
		return nil, nil, err
	}
	dv := map[string]verdict{}
	for p, d := range deps {
		dv[p] = readVerdict(d, full)
	}
	var out []scored
	for _, e := range es {
		if strings.HasSuffix(e.Name, ".txtar") {
			out = append(out, scoreTxtar(e, full)...)
			continue
		}
		v := readVerdict(e.Dir, full)
		s, why := scoreNamed(e.Name, e.Kind, e.Msg, v)
		s, why = blameAdjust(e.Kind, e.Msg, v, s, why)
		r := scored{entry: e, v: v, score: s, why: why}
		if e.Deps != "" {
			var deps []depFail
			for _, d := range strings.Split(e.Deps, ",") {
				vd := dv[d]
				switch vd.class {
				case "FAILED-WRITE":
					deps = append(deps, depFail{path: short(d), class: "FAILED-WRITE"})
				case "FAILED":
					deps = append(deps, depFail{path: short(d), class: "FAILED", first: vd.msg, bankerFn: vd.bankerFn})
				case "REFUSED":
					m := vd.msg
					if parts := strings.SplitN(m, ": ", 2); len(parts) == 2 {
						m = parts[1]
					}
					deps = append(deps, depFail{path: short(d), class: "REFUSED", refused: m})
				default:
					continue
				}
				r.depFailures = append(r.depFailures, d+" "+vd.class)
			}
			r.score, r.why = depAdjust(e.Kind, e.Msg, v, deps, r.score, r.why)
		}
		out = append(out, r)
	}
	return out, dv, nil
}

func row(r scored) string {
	exp := r.Kind
	if r.Msg != "" {
		exp += " (" + clean(r.Msg) + ")"
	}
	s := fmt.Sprintf("%s %s %s %s", r.Name, strings.ReplaceAll(r.Kind, " ", "_"), r.v.class, r.score)
	if r.why != "" {
		s += " " + r.why
	}
	if r.v.msg != "" {
		s += " | " + r.v.msg
	}
	if r.v.refusal != "" && r.v.class != "REFUSED" {
		s += " | refused: " + r.v.refusal
	}
	if r.Msg != "" {
		s += " | expected: " + clean(r.Msg)
	}
	return s
}

func score(work, outPath, stamp, diag string, full bool) error {
	if err := loadLoopholes("filetests/loopholes.txt"); err != nil {
		return err
	}
	loadDiagnoses(diag)
	rs, dv, err := scoreAll(work, full)
	if err != nil {
		return err
	}
	n, a, d, o := 0, 0, 0, 0
	uniq := map[string]string{}
	others := map[string]int{}
	var dis []scored
	for _, r := range rs {
		switch r.score {
		case "AGREE":
			a++
			n++
		case "DISAGREE":
			d++
			n++
			dis = append(dis, r)
		default:
			o++
			key := r.why
			if r.v.msg != "" && r.v.class == "REFUSED" {
				key = "refused: " + refusalKey(r.v.msg)
			} else if r.Kind == "err" {
				key = "expected error: " + errKey(r.Msg)
			}
			others[key]++
		}
		uniq[r.Name] = r.score
	}
	var b strings.Builder
	b.WriteString("# oracle/FILETESTS: written by check-filetests.sh (T104b) from gno's interrealm tests: every\n")
	b.WriteString("# gnovm/tests/files/zrealm*.gno and *cross*.gno (a file matching both is a row in each) and the 7\n")
	b.WriteString("# interrealm_*.txtar, each run with -realms -verify; the imported /r/ packages are proved once each (== imported realms).\n")
	b.WriteString("# row: <file> <expected> <verdict> AGREE|DISAGREE|OTHER [reason] | <tool's message> | expected: <VM message>\n")
	b.WriteString("# expected: own:<kind> (the VM panics on an ownership check; :recovered when the file prints it), err (another error), ok.\n")
	b.WriteString("# per realm: a txtar is one row per realm file inside it (named <txtar>:<pkgpath>); its expected kind goes to the realm the VM message names, the others expect ok.\n")
	b.WriteString("# blamed line: where a filetest's // Error: names file.gno:LINE, a FAILED-WRITE agrees only at that same line.\n")
	b.WriteString("# known-open loopholes: a FAILED-WRITE on a file listed in filetests/loopholes.txt (the VM lets the write pass, its own comment calls borrow rule #2 open) is OTHER, never DISAGREE or AGREE: the model follows the spec.\n")
	b.WriteString("# a txtar `! gnokey ...` command is expected to fail; its following stderr is the expectation of the realm (and function) the command calls, and `##` blocks are prose.\n")
	if stamp != "" {
		b.WriteString("# " + stamp + "\n")
	}
	ua, un := 0, 0
	for _, s := range uniq {
		if s == "AGREE" {
			ua++
		}
		if s != "OTHER" {
			un++
		}
	}
	fmt.Fprintf(&b, "agree: %d of %d scored\n", a, n)
	dd := map[string]bool{}
	for _, r := range dis {
		dd[r.Name] = true
	}
	fmt.Fprintf(&b, "disagree: %d (rows; %d distinct files, each listed below)\n", d, len(dd))
	fmt.Fprintf(&b, "other: %d\n", o)
	fmt.Fprintf(&b, "rows: %d (%d distinct files; distinct: agree %d of %d scored)\n", len(rs), len(uniq), ua, un)
	cls := map[string]int{}
	for _, r := range rs {
		cls[r.v.class]++
	}
	b.WriteString("verdicts:")
	for _, k := range sortedKeys(cls) {
		fmt.Fprintf(&b, " %s %d", k, cls[k])
	}
	b.WriteString("\n\n== DISAGREE, by reason (each a finding; not fixed here)\n")
	sort.SliceStable(dis, func(i, j int) bool { return dis[i].why < dis[j].why })
	seen := map[string]bool{}
	last := ""
	for _, r := range dis {
		if seen[r.Name] {
			continue
		}
		seen[r.Name] = true
		if r.why != last {
			b.WriteString("# " + r.why + "\n")
			last = r.why
		}
		fmt.Fprintf(&b, "DISAGREE %s expected %s, verdict %s: %s\n", r.Name, r.Kind, r.v.class, diagnosis(r))
	}
	b.WriteString("\n== OTHER, by reason (count)\n")
	type kv struct {
		k string
		n int
	}
	var ks []kv
	for k, v := range others {
		ks = append(ks, kv{k, v})
	}
	sort.Slice(ks, func(i, j int) bool { return ks[i].n > ks[j].n || ks[i].n == ks[j].n && ks[i].k < ks[j].k })
	for _, x := range ks {
		fmt.Fprintf(&b, "%4d %s\n", x.n, x.k)
	}
	b.WriteString("\n== imported realms (proved once each; a file importing one lists it when it fails)\n")
	for _, p := range sortedKeys(dv) {
		v := dv[p]
		fmt.Fprintf(&b, "%s %s", p, v.class)
		if v.msg != "" {
			b.WriteString(" | " + v.msg)
		}
		b.WriteString("\n")
	}
	b.WriteString("\n== rows\n")
	for _, r := range rs {
		b.WriteString(row(r))
		if len(r.depFailures) > 0 {
			b.WriteString(" | imports failing: " + strings.Join(r.depFailures, ", "))
		}
		b.WriteString("\n")
	}
	return os.WriteFile(outPath, []byte(b.String()), 0o644)
}

var lineNoRe = regexp.MustCompile(`^\S+:\d+: `)
var quotedRe = regexp.MustCompile("`[^`]*`|\"[^\"]*\"")

func refusalKey(msg string) string {
	m := lineNoRe.ReplaceAllString(msg, "")
	m = quotedRe.ReplaceAllString(m, "_")
	if i := strings.IndexAny(m, ":"); i > 20 {
		m = m[:i]
	}
	if len(m) > 110 {
		m = m[:110]
	}
	return m
}

var posRe = regexp.MustCompile(`^\S+\.gno:\d+:\d+(-\d+)?: `)

func errKey(msg string) string {
	m := posRe.ReplaceAllString(msg, "")
	m = regexp.MustCompile(`gno\.land/\S+`).ReplaceAllString(m, "_")
	if len(m) > 80 {
		m = m[:80]
	}
	return m
}

// ci: translation only; fails when a row's translation class (refused with
// its message, or translated) drifts from the recorded oracle/FILETESTS.
func ci(work, recorded string) error {
	if err := loadLoopholes("filetests/loopholes.txt"); err != nil {
		return err
	}
	rs, _, err := scoreAll(work, false)
	if err != nil {
		return err
	}
	es, _, _ := loadManifest(work)
	dirOf := map[string]string{}
	for _, e := range es {
		dirOf[e.Name] = e.Dir
	}
	rec, recAgg := map[string]string{}, map[string]string{}
	if b, err := os.ReadFile(recorded); err == nil {
		inRows := false
		for _, l := range strings.Split(string(b), "\n") {
			if l == "== rows" {
				inRows = true
				continue
			}
			if f := strings.Fields(l); inRows && len(f) >= 3 {
				c := refusalOf(l, f[2])
				rec[f[0]+" "+f[1]] = c
				if _, ok := recAgg[f[0]]; !ok && strings.HasSuffix(f[0], ".txtar") {
					recAgg[f[0]] = c
				}
			}
		}
	}
	bad, ref := 0, 0
	compare := func(name, kind, c string) {
		want, ok := rec[name+" "+kind]
		switch {
		case len(rec) == 0:
		case !ok:
			fmt.Printf("check-filetests: %s not recorded in oracle/FILETESTS\n", name)
			bad++
		case want != c:
			fmt.Printf("check-filetests: %s drifted: recorded %q, now %q\n", name, want, c)
			bad++
		}
	}
	// a txtar's realms are recorded one row each; an oracle from before that
	// (one row per txtar) is still compared, by its aggregate refusal
	groups := map[string][]scored{}
	for _, r := range rs {
		if c := r.v.refusal; c != "" {
			ref++
		}
		if i := strings.Index(r.Name, ".txtar:"); i >= 0 {
			t := r.Name[:i+len(".txtar")]
			groups[t] = append(groups[t], r)
			continue
		}
		compare(r.Name, r.Kind, r.v.refusal)
	}
	for _, t := range sortedKeys(groups) {
		g := groups[t]
		whole := true
		for _, r := range g {
			if _, ok := rec[r.Name+" "+r.Kind]; !ok {
				whole = false
			}
		}
		if !whole {
			if _, ok := recAgg[t]; !ok {
				for _, r := range g {
					compare(r.Name, r.Kind, r.v.refusal)
				}
				continue
			}
			want, c := recAgg[t], readVerdict(dirOf[t], false).refusal
			if want != c {
				fmt.Printf("check-filetests: %s drifted: recorded %q, now %q\n", t, want, c)
				bad++
			}
			continue
		}
		for _, r := range g {
			compare(r.Name, r.Kind, r.v.refusal)
		}
	}
	fmt.Printf("check-filetests -ci: %d rows, %d with a refusal, %d translated whole, %d drifted\n", len(rs), ref, len(rs)-ref, bad)
	if len(rec) == 0 {
		return fmt.Errorf("no recorded rows in %s", recorded)
	}
	if bad > 0 {
		return fmt.Errorf("%d rows drifted from %s", bad, recorded)
	}
	return nil
}

// refusalOf is a recorded row's first refusal, "" when nothing was refused.
func refusalOf(l, class string) string {
	parts := strings.Split(l, " | ")
	for i, p := range parts {
		if i == 1 && class == "REFUSED" {
			return p
		}
		if r, ok := strings.CutPrefix(p, "refused: "); ok {
			return r
		}
	}
	return ""
}

// diagnoses are the hand-written ones (diagnoses.txt), by file name.
var diagnoses = map[string]string{}

func loadDiagnoses(path string) {
	b, err := os.ReadFile(path)
	if err != nil {
		return
	}
	for _, l := range strings.Split(string(b), "\n") {
		if k, v, ok := strings.Cut(l, " "); ok && !strings.HasPrefix(l, "#") {
			diagnoses[k] = v
		}
	}
}

func diagnosis(r scored) string {
	if d, ok := diagnoses[filepath.Base(r.Name)]; ok {
		return d
	}
	d := ""
	switch {
	case strings.HasPrefix(r.Kind, "own:construct"):
		d = "construction of a foreign /r/ type is not refused (§6 row 6 not implemented)"
	case strings.HasPrefix(r.Kind, "own:conversion"):
		d = "the conversion from a foreign-readonly value is a path cut in the model (§1), and no CUT was reported at its site"
	case strings.HasPrefix(r.Kind, "own:cross"):
		d = "cross/cur-call misuse is not checked by the model"
	case strings.HasPrefix(r.Kind, "own:banker"):
		d = "a banker panic is not checked by the model"
	case strings.HasPrefix(r.Kind, "own:persist"):
		d = "storing a realm value is not refused (§6 row 4 not implemented)"
	case strings.HasPrefix(r.Kind, "own:frozen"):
		d = "a write to a frozen /p/ object is not refused (§6 row 3)"
	case strings.HasPrefix(r.Kind, "own:write"):
		d = "no write check fails at the foreign write"
	case r.v.class == "FAILED-WRITE":
		d = "a write check fails though the VM allows the write"
	default:
		d = "refused by the realm model though the VM runs it"
	}
	if r.v.msg != "" {
		d += " [" + r.v.msg + "]"
	}
	if len(r.depFailures) > 0 {
		d += " (imports failing: " + strings.Join(r.depFailures, ", ") + ")"
	}
	return d
}

func under(work, p string) string {
	if filepath.IsAbs(p) {
		return p
	}
	return filepath.Join(work, p)
}
