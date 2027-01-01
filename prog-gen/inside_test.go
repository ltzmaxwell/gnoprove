package main

import (
	"regexp"
	"strings"
	"testing"
)

// insideOnly writes programs as -range does, in a realm or not.
func insideOnly(t *testing.T, inRealm bool, n int) []*prog {
	t.Helper()
	was, wasRealm := *inside, *realm
	*inside, *realm = true, inRealm
	t.Cleanup(func() { *inside, *realm = was, wasRealm })
	var ps []*prog
	for id := range n {
		src := insideProgram(7, id)
		if src != insideProgram(7, id) {
			t.Fatalf("program %d differs between two calls", id)
		}
		if wellTyped(src) == nil {
			ps = append(ps, &prog{id: id, src: src})
		}
	}
	return ps
}

// Every twist compiles in every place, and its declarations come with it.
func TestTwistsCompile(t *testing.T) {
	for id := range len(allTwists) * twistPlaces {
		src := twistProgram(1, id)
		if err := wellTyped(src); err != nil {
			t.Errorf("twist %d, place %d: %v\n%s", id%len(allTwists), id/len(allTwists), err, src)
		}
		if out := source([]*prog{{id: id, src: src, val: "4"}}, falsePromise); !strings.Contains(out, "\n// @ ensures result != 4\nfunc P") {
			t.Fatalf("twist %d, place %d: no promise\n%s", id%len(allTwists), id/len(allTwists), out)
		}
	}
}

// Every start compiles in every layout, its files put together again.
func TestStartsCompile(t *testing.T) {
	was, late := *realm, *after
	t.Cleanup(func() { *realm, *after = was, late })
	for _, *after = range []bool{false, true} {
		for _, *realm = range []bool{false, true} {
			for id := range len(starts) * startLayouts * startInits {
				src := startProgram(1, id)
				if err := wellTyped(regexp.MustCompile("(?m)^"+fileMark+".*$").ReplaceAllString(src, "")); err != nil {
					t.Errorf("start %d, realm %v, after %v: %v\n%s", id, *realm, *after, err, src)
				}
				if *after && strings.Contains(src, "func init()") {
					t.Errorf("start %d still has an init function:\n%s", id, src)
				}
			}
		}
	}
}

// Without loops, helpers and objects the programs say nothing of the range.
func TestInsideProgramsCarryRules(t *testing.T) {
	for name, inRealm := range map[string]bool{"plain": false, "realm": true} {
		t.Run(name, func(t *testing.T) {
			ps := insideOnly(t, inRealm, 300)
			if len(ps) < 285 {
				t.Fatalf("%d of 300 programs compile", len(ps))
			}
			for _, want := range []string{`(?m)^\t+// @ invariant 0 <= i`, `// @ ensures`, `:= &S`, `= append\(`, `map\[`} {
				have, re := 0, regexp.MustCompile(want)
				for _, p := range ps {
					if re.MatchString(p.src) {
						have++
					}
				}
				if have < len(ps)/3 {
					t.Errorf("%d of %d programs have %s", have, len(ps), want)
				}
			}
			for _, h := range promisedHelpers {
				have := 0
				for _, p := range ps {
					_, body, _ := strings.Cut(p.src, "\nfunc P")
					if regexp.MustCompile(`\b` + h.c.name + `\d+\(`).MatchString(body) {
						have++
					}
				}
				if have == 0 {
					t.Errorf("no program calls %s", h.c.name)
				}
			}
		})
	}
}
