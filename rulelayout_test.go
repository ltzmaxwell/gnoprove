package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// A rule that goes on below its first line is read to its end or refused,
// however the lines under it are laid out; here and in a -spec file.
func TestNoRestIsDropped(t *testing.T) {
	setGnoRoot(t)
	const source = "package a\n\ntype T struct{ n int }\n\nvar g int\n\nfunc Set(cur realm, n int) { g = n }\n\nfunc (t *T) Put(n int) { t.n = n }\n\n@F\nfunc F(n int) int {\n\tk := 0\n\t@L\n\tfor i := 0; i < n; i++ {\n\t\tk++\n\t}\n\treturn k\n}\n\n@P\n"
	const rules = "package a\n\n@F\nfunc F(n int) int {\n\t@L\n\tfor i := 0; i < n; i++ {\n\t}\n}\n\n@P\n"
	heads := []struct{ at, rule string }{
		{"@P", "invariant g >= 0"}, {"@P", "invariant T(t): t.n >= 0"}, {"@P", "rule r: g >= 0"},
		{"@F", "requires n >= 0"}, {"@F", "ensures result >= 0"}, {"@L", "invariant k >= 0"},
	}
	between := []string{"", "//\n", "// a note\n", "// @\n", "\n", "\t// @\n", "// // @ k\n", "// @ && 1 < 2\n", "// @ && 1 < 2\n// a note\n", "// @ && 1 < 2\n\t// @ && 2 < 3\n"}
	layouts := []string{"// @ %s", "//@ %s", " // @ %s", "\t// @ %s", "\t\t// @ %s", "//\t@ %s", "// %s", "//   %s", "\t//  %s", "/* @ %s */", "// @ && 1 < 2 // @ %s"}
	signs := []string{"&& 7777 < 7778", "|| 7777 < 7778", "==> 7777 < 7778", "<==> 7777 < 7778", "== 7777", "+ 7777 > 0", "< 7777", "- 7777 < 0", "* 7777 == 0", "(7777)"}
	step := 7
	if testing.Short() {
		step = 61
	}
	var mu sync.Mutex
	read, refused, n := map[string]int{}, 0, 0
	dir := t.TempDir()
	defer func(was string) { sidecarSpecFlag = was }(sidecarSpecFlag)
	for _, apart := range []bool{false, true} {
		sidecarSpecFlag = ""
		var wg sync.WaitGroup
		free := make(chan bool, 8)
		if apart {
			free = make(chan bool, 1) // the flag is one for the whole program
		}
		for _, h := range heads {
			try := func(comment string) (string, string) { // what is emitted, what is refused
				fill := func(text string) string {
					var out []string
					for _, l := range strings.Split(text, "\n") {
						code := strings.TrimLeft(l, "\t")
						if !strings.HasPrefix(code, "@") {
							out = append(out, l)
						} else if code == h.at {
							for _, c := range strings.Split(comment, "\n") {
								out = append(out, l[:len(l)-len(code)]+c)
							}
						}
					}
					return strings.Join(out, "\n")
				}
				mu.Lock()
				n++
				src, spec := filepath.Join(dir, fmt.Sprint(n)+".gno"), filepath.Join(dir, fmt.Sprint(n)+".rules")
				mu.Unlock()
				text := "// PKGPATH: gno.land/r/demo/a\n" + source
				if apart {
					sidecarSpecFlag = spec
					_ = os.WriteFile(spec, []byte(fill(rules)), 0o644)
					text = strings.NewReplacer("@F\n", "", "\t@L\n", "", "@P\n", "").Replace(text)
				} else {
					text = fill(text)
				}
				if err := os.WriteFile(src, []byte(text), 0o644); err != nil {
					t.Fatal(err)
				}
				vpr, tr, err := translatePackage([]string{src}, false)
				if err != nil {
					return "", err.Error()
				}
				return notCode.ReplaceAllString(vpr, ""), strings.Join(tr.refusals(), "; ")
			}
			name := fmt.Sprintf("apart %v, %s", apart, h.rule)
			if _, no := try("// @ " + h.rule); no != "" {
				t.Fatalf("%s: the rule alone is refused: %s", name, no)
			}
			i := 0
			for _, sep := range between {
				under := strings.Split(strings.TrimSuffix(sep, "\n"), "\n")
				note := sep != "" && !strings.HasPrefix(strings.TrimSpace(under[len(under)-1]), "// @")
				for _, l := range layouts {
					for _, s := range signs {
						if i++; i%step != 0 && !(sep == "" && l == layouts[0] && s == signs[0]) {
							continue
						}
						if apart && i%(3*step) != 0 && i != 1 {
							continue
						}
						comment := "// @ " + h.rule + "\n" + sep + fmt.Sprintf(l, s)
						wg.Add(1)
						free <- true
						go func() {
							defer wg.Done()
							got, no := try(comment)
							<-free
							mu.Lock()
							defer mu.Unlock()
							switch {
							case no != "":
								refused++
							case strings.Contains(got, "7777"):
								read[name]++
							case !strings.Contains(l, "@") && (sep == "\n" || note && strings.Contains("-*(", s[:1])):
								// another comment, or a list of notes
							default:
								t.Errorf("%s: dropped without a word:\n%s", name, comment)
							}
						}()
					}
				}
			}
			wg.Wait()
			if read[name] == 0 {
				t.Errorf("%s: no second line was read", name)
			}
		}
	}
	t.Logf("%d programs, read %v, refused %d", n, read, refused)
}

// Each -spec given is read, and a certificate that records two is checked with both.
func TestEverySpecFileCounts(t *testing.T) {
	defer func(was string) { sidecarSpecFlag = was }(sidecarSpecFlag)
	sidecarSpecFlag = ""
	for _, files := range []string{"a", "b,c"} {
		if err := addSpecFiles(files); err != nil {
			t.Fatal(err)
		}
	}
	if sidecarSpecFlag != "a,b,c" {
		t.Errorf("-spec a -spec b,c reads %q", sidecarSpecFlag)
	}
	if got, _ := certArgValue([]string{"-spec", "a", "-verify", "-spec=b,c"}, "spec"); got != "a,b,c" {
		t.Errorf("a certificate of both reads %q", got)
	}
}
