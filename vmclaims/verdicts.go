// Reading the prover's answer about a file of claims.
package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

const outOfTime = "vmclaims: out of time"

var (
	claimName = regexp.MustCompile(`^.+_v([np])([0-9]+)$`)
	method    = regexp.MustCompile(`(?m)^method (\w+)\(.*(?:\n[ \t]+(?:requires|ensures|returns|decreases)\b.*)*\n\{`)
	rejected  = regexp.MustCompile(`(?m)^(?:\S*/)?w\.gno:([0-9]+): in (\S+): \[ *[0-9]+\] (.*)$`)
	refused   = regexp.MustCompile(`(?m)^(?:\S*/)?w\.gno:([0-9]+): (.*)$`)
	passed    = regexp.MustCompile(`(?m)^(?:gate passed: [1-9]|(?:verified|conditional) [1-9]|experimental check passed: [1-9])`)
)

// viper is what gnoprove wrote for the prover.
func viper(dir string) string {
	text, err := os.ReadFile(filepath.Join(dir, "w.vpr"))
	if err != nil {
		text, _ = os.ReadFile(filepath.Join(dir, "vpr", "w.vpr"))
	}
	return string(text)
}

// verdicts counts the claims that the prover was given and answered. A claim
// is accepted when no error stands on a line of its function: an error in a
// function literal names the literal only. Any other message there, such as a
// line that gnoprove leaves out, means that the claim was not asked. fails
// names a function with an error that is neither a claim nor main.
func verdicts(text, out, vpr string) (a answer) {
	given := map[string]bool{}
	for _, m := range method.FindAllStringSubmatch(vpr, -1) {
		if c := claimName.FindStringSubmatch(m[1]); c != nil {
			given[c[1]+c[2]] = true
		}
	}
	lines, leftOut := map[int]bool{}, map[int]bool{}
	for _, m := range refused.FindAllStringSubmatch(out, -1) {
		if !rejected.MatchString(m[0]) {
			var l int
			fmt.Sscan(m[1], &l)
			leftOut[l] = true
		}
	}
	for _, m := range rejected.FindAllStringSubmatch(out, -1) {
		if !strings.Contains(m[3], "might ") {
			return a // the prover could not read the file
		}
		var l int
		fmt.Sscan(m[1], &l)
		lines[l] = true
	}
	if strings.Contains(out, outOfTime) || len(lines) == 0 && !passed.MatchString(out) {
		return a
	}
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "w.gno", text, 0)
	if err != nil {
		return a
	}
	for _, d := range f.Decls {
		fd, ok := d.(*ast.FuncDecl)
		if !ok {
			continue
		}
		bad, asked := false, true
		for l := fset.Position(fd.Pos()).Line; l <= fset.Position(fd.End()).Line; l++ {
			bad, asked = bad || lines[l], asked && !leftOut[l]
		}
		c := claimName.FindStringSubmatch(fd.Name.Name)
		if c == nil && bad && fd.Name.Name != "main" {
			a.fails = fd.Name.Name
		}
		if c == nil || !given[c[1]+c[2]] {
			continue
		}
		switch {
		case !asked:
		case c[1] == "n":
			a.answered++
			if !bad {
				a.wrong = append(a.wrong, fd.Name.Name)
			}
		case !bad:
			a.known++
		}
	}
	return a
}
