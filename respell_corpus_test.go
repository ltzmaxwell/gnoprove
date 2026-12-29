//go:build corpus

package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

var (
	clauseLine = regexp.MustCompile(`(?m)^(\s*(?://\s*@\s*)?)(requires|ensures|invariant)(\s+)(.*)$`)
	typeHead   = regexp.MustCompile(`^[A-Za-z_]\w*(\(\w+\))?:\s+`)
	notRespelt = regexp.MustCompile(`//|::|\bis [A-Z]|^(forall|exists|unfolding|for each|assume)`)
	nameDot    = regexp.MustCompile(`(^|[^\w.)"\]])([a-z]\w*)\.([A-Za-z]\w*)`)
)

// respell writes every promise of src another way that means the same.
func respell(src string, as func(string) string) string {
	return clauseLine.ReplaceAllStringFunc(src, func(l string) string {
		m := clauseLine.FindStringSubmatch(l)
		head := ""
		if m[2] == "invariant" {
			head = typeHead.FindString(m[4])
		}
		if body := m[4][len(head):]; !notRespelt.MatchString(body) {
			return m[1] + m[2] + m[3] + head + as(body)
		}
		return l
	})
}

// TestEqualSpellings: each closed wrong proof stays closed when its promises
// are put in brackets, so no check reads their text and misses one (FP-179).
func TestEqualSpellings(t *testing.T) {
	files, err := filepath.Glob("fp/*/witness.gno")
	if err != nil || len(files) < 150 {
		t.Fatal(err, len(files))
	}
	// What a translation refuses and forgets: the rest may name things anew.
	sum := func(mod []byte, src string) (bool, int, int) {
		f := filepath.Join(t.TempDir(), "witness.gno")
		if err := os.WriteFile(f, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		if mod != nil {
			if err := os.WriteFile(filepath.Join(filepath.Dir(f), "gnomod.toml"), mod, 0o644); err != nil {
				t.Fatal(err)
			}
		}
		vpr, tr, err := translatePackage([]string{f}, false)
		if err != nil {
			return true, 0, 0
		}
		return len(tr.refusals()) > 0, strings.Count(vpr, "not given back"), strings.Count(vpr, "ClosureOwn")
	}
	ways := map[string]func(string) string{
		"((P))":               func(s string) string { return "((" + s + "))" },
		"true && (P) && true": func(s string) string { return "true && (" + s + ") && true" },
		"(x).f": func(s string) string {
			return nameDot.ReplaceAllStringFunc(s, func(m string) string {
				p := nameDot.FindStringSubmatch(m)
				return p[1] + "(" + p[2] + ")." + p[3]
			})
		},
	}
	tried := 0
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		src := string(b)
		mod, _ := os.ReadFile(filepath.Join(filepath.Dir(f), "gnomod.toml"))
		refused, forgets, owns := sum(mod, src)
		for way, as := range ways {
			other := respell(src, as)
			if other == src {
				continue
			}
			tried++
			if r, n, o := sum(mod, other); !r && (refused || n != forgets || o != owns) {
				t.Errorf("%s as %s: refused %v, forgets %d/%d; as written: refused %v, forgets %d/%d", f, way, r, n, o, refused, forgets, owns)
			}
		}
	}
	if tried < 300 {
		t.Errorf("only %d rewritten files", tried)
	}
}
