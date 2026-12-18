package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// A shell function called before its definition stops the script there with
// "command not found": run.sh once ran only its first 430 lines.
func TestScriptHelpersDefinedBeforeUse(t *testing.T) {
	files, _ := filepath.Glob("scripts/*.sh")
	def := regexp.MustCompile(`^([a-z_][a-z0-9_]*)\(\) *\{`)
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		lines := strings.Split(string(b), "\n")
		defs := map[string]int{}
		for i, l := range lines {
			if m := def.FindStringSubmatch(l); m != nil {
				if _, ok := defs[m[1]]; !ok {
					defs[m[1]] = i
				}
			}
		}
		for name, at := range defs {
			use := regexp.MustCompile(`^` + name + `( |$)`)
			for i := 0; i < at; i++ {
				if use.MatchString(lines[i]) {
					t.Errorf("%s:%d calls %s, defined at line %d", f, i+1, name, at+1)
					break
				}
			}
		}
	}
}
