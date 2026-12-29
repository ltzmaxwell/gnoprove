package main

import (
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// TestForgetBindersNeverShadow checks every translated opq file: no method may
// declare a name (parameter, result, local) that is also a forall/exists
// binder in its contract or body. Viper rejects the whole file when one does.
func TestForgetBindersNeverShadow(t *testing.T) {
	files, err := filepath.Glob("testdata/opq/*.gno")
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range files {
		vpr, _, err := translatePackage([]string{file}, false)
		if err != nil {
			continue // refused: nothing is emitted
		}
		for _, m := range viperMethods(vpr) {
			declared := m.declared()
			for _, b := range m.binders() {
				if declared[b] {
					t.Errorf("%s: method %s declares %q and also binds it in a forall/exists", file, m.name, b)
				}
			}
		}
	}
}

type viperMethod struct {
	name string
	body string
}

var reMethodSplit = regexp.MustCompile(`(?m)^(?:method|predicate|function|domain|field|adt)\s`)

func viperMethods(vpr string) []viperMethod {
	vpr = regexp.MustCompile(`//[^\n]*`).ReplaceAllString(vpr, "")
	locs := reMethodSplit.FindAllStringIndex(vpr, -1)
	var out []viperMethod
	for i, loc := range locs {
		end := len(vpr)
		if i+1 < len(locs) {
			end = locs[i+1][0]
		}
		chunk := vpr[loc[0]:end]
		m := regexp.MustCompile(`^method\s+(\w+)\(`).FindStringSubmatch(chunk)
		if m == nil {
			continue
		}
		out = append(out, viperMethod{name: m[1], body: chunk})
	}
	return out
}

var (
	reMethodSig = regexp.MustCompile(`^method\s+(\w+)\(([^)]*)\)(?:\s+returns\s*\(([^)]*)\))?`)
	reVarDecl   = regexp.MustCompile(`(?m)\bvar\s+([A-Za-z_$][\w$]*)\s*:`)
	reQuant     = regexp.MustCompile(`\b(?:forall|exists)\s+`)
)

func (m viperMethod) declared() map[string]bool {
	out := map[string]bool{}
	sig := reMethodSig.FindStringSubmatch(m.body)
	if sig == nil {
		return out
	}
	for _, group := range []string{sig[2], sig[3]} {
		for _, name := range bindingNames(group) {
			out[name] = true
		}
	}
	for _, d := range reVarDecl.FindAllStringSubmatch(m.body, -1) {
		out[d[1]] = true
	}
	return out
}

func (m viperMethod) binders() []string {
	var out []string
	seen := map[string]bool{}
	for _, q := range reQuant.FindAllStringIndex(m.body, -1) {
		rest := m.body[q[1]:]
		at := strings.Index(rest, "::")
		if at < 0 {
			continue
		}
		for _, name := range bindingNames(rest[:at]) {
			if !seen[name] {
				seen[name] = true
				out = append(out, name)
			}
		}
	}
	return out
}

// bindingNames takes "a: Int, b: T" and returns a and b.
func bindingNames(s string) []string {
	var out []string
	depth, start := 0, 0
	flush := func(part string) {
		if i := strings.IndexByte(part, ':'); i > 0 {
			if name := strings.TrimSpace(part[:i]); name != "" {
				out = append(out, name)
			}
		}
	}
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '[', '{', '(':
			depth++
		case ']', '}', ')':
			depth--
		case ',':
			if depth == 0 {
				flush(s[start:i])
				start = i + 1
			}
		}
	}
	flush(s[start:])
	return out
}

// TestForgetTermsNotMergedAcrossValues: a value read before a later operand's
// user call is not the location that call may leave behind, so the forget
// after the call names both, never one text (A90, A99).
func TestForgetTermsNotMergedAcrossValues(t *testing.T) {
	cases := []struct {
		file, method, call string
		saved, live        string // capture lines; live "" means a quantified term
		quantified         string
	}{
		{"testdata/opq/merge_swap.gno", "W", "Swap()",
			`^\s*((?:tmp|pg)\d+) := globals\(\)\.glob_s$`, `^\s*((?:tmp|pg)\d+) := globals\(\)\.glob_s$`, ""},
		{"testdata/opq/merge_field.gno", "W2", "O_Reset(",
			`^\s*((?:tmp|pg)\d+) := o\.O_s$`, `^\s*((?:tmp|pg)\d+) := o\.O_s$`, ""},
		{"testdata/opq/merge_field.gno", "E", "bump(",
			`^\s*((?:tmp|pg)\d+) := aloc\(es\.slice_arr, es\.slice_off \+ i_c\.ptr_Int\)\.elem_Ref$`, "",
			`exhale forall hr[0-9]+: Ref :: \{ hr[0-9]+\.K_X \}`},
		{"testdata/opq/merge_field.gno", "D", "repoint(",
			`^\s*((?:tmp|pg)\d+) := p_c\.ptr_Ref$`, `^\s*((?:tmp|pg)\d+) := p_c\.ptr_Ref$`, ""},
		{"testdata/opq/merge_field.gno", "R", "grow(",
			`^\s*(pg\d+) := tmp\d+$`, `^\s*((?:tmp|pg)\d+) := s_c\.ptr_Ref$`, ""},
	}
	vprs := map[string]string{}
	for _, tc := range cases {
		vpr, ok := vprs[tc.file]
		if !ok {
			var err error
			vpr, _, err = translatePackage([]string{tc.file}, false)
			if err != nil {
				t.Fatalf("%s: %v", tc.file, err)
			}
			vprs[tc.file] = vpr
		}
		var body string
		for _, m := range viperMethods(vpr) {
			if m.name == tc.method {
				body = m.body
			}
		}
		if body == "" {
			t.Fatalf("%s: %s is not emitted", tc.file, tc.method)
		}
		lines := strings.Split(body, "\n")
		call := -1
		for i, l := range lines {
			if strings.Contains(l, tc.call) && strings.Contains(l, ":=") {
				call = i
			}
		}
		if call < 0 {
			t.Fatalf("%s %s: the call to %s is not emitted:\n%s", tc.file, tc.method, tc.call, body)
		}
		saved := nearest(lines, call, tc.saved, true)
		var live string
		if tc.live != "" {
			live = nearest(lines, call, tc.live, false)
		}
		if saved == "" {
			t.Fatalf("%s %s: no temporary holds the value read before %s:\n%s", tc.file, tc.method, tc.call, body)
		}
		if live != "" && live == saved {
			t.Fatalf("%s %s: the value before and the location after %s share %s:\n%s", tc.file, tc.method, tc.call, saved, body)
		}
		if !forgotTerm(lines, call, saved) {
			t.Errorf("%s %s: the value read before %s (%s) is not forgotten after the call:\n%s", tc.file, tc.method, tc.call, saved, body)
		}
		if live != "" {
			if !forgotTerm(lines, call, live) {
				t.Errorf("%s %s: the location after %s (%s) is not forgotten after the call:\n%s", tc.file, tc.method, tc.call, live, body)
			}
		} else if !regexp.MustCompile(tc.quantified).MatchString(strings.Join(lines[call:], "\n")) {
			t.Errorf("%s %s: the location after %s is not covered by a forget term:\n%s", tc.file, tc.method, tc.call, body)
		}
	}
}

// nearest returns the capture group of the closest matching line: the last
// one before at, or the first one after it.
func nearest(lines []string, at int, re string, before bool) string {
	r := regexp.MustCompile(re)
	if before {
		for i := at - 1; i >= 0; i-- {
			if m := r.FindStringSubmatch(lines[i]); m != nil {
				return m[1]
			}
		}
		return ""
	}
	for i := at + 1; i < len(lines); i++ {
		if m := r.FindStringSubmatch(lines[i]); m != nil {
			return m[1]
		}
	}
	return ""
}

// forgotTerm reports whether an exhale after the call names tmp.
func forgotTerm(lines []string, after int, tmp string) bool {
	r := regexp.MustCompile(`\b` + regexp.QuoteMeta(tmp) + `\b`)
	for i := after + 1; i < len(lines); i++ {
		if strings.HasPrefix(strings.TrimSpace(lines[i]), "exhale ") && r.MatchString(lines[i]) {
			return true
		}
	}
	return false
}

