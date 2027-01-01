package main

// Which files of a folder are one package, and what that package's path is, as
// the VM decides both: gnolang.ReadMemPackage for a folder, gnovm/pkg/test for
// a file test, gnomod for the path. pkgfiles_test.go compares the two.

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/gnolang/gno/gnovm/pkg/gnomod"
	vmtest "github.com/gnolang/gno/gnovm/pkg/test"
)

// isFileTest reports a `_filetest.gno`: a program of its own, loaded alone.
func isFileTest(name string) bool { return strings.HasSuffix(name, "_filetest.gno") }

// isTestFile reports a file that is no part of the package its folder holds: a
// `_test.gno` or a `_filetest.gno` (T179 fix8 finding C).
func isTestFile(name string) bool { return strings.HasSuffix(name, "_test.gno") || isFileTest(name) }

// packageFile reports a file of the package its folder holds: the VM passes
// over the names with a dot in front, and over tests.
func packageFile(name string) bool {
	return strings.HasSuffix(name, ".gno") && !strings.HasPrefix(name, ".") && !isTestFile(name)
}

// codeFile is packageFile without the sidecar files, which hold rules only.
func codeFile(name string) bool { return packageFile(name) && !strings.HasSuffix(name, ".spec.gno") }

// loadedWith reports whether the VM loads the file named other with the file
// named self of the same folder.
func loadedWith(self, other string) bool {
	if isFileTest(self) || strings.HasPrefix(self, ".") {
		return false
	}
	inTest := isTestFile(self) && strings.HasSuffix(other, "_test.gno") && !strings.HasPrefix(other, ".")
	return packageFile(other) || inTest
}

// filesOf lists the files of dir that keep accepts, in name order.
func filesOf(dir string, keep func(name string) bool) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, e := range entries {
		if path := filepath.Join(dir, e.Name()); !e.IsDir() && keep(e.Name()) && !isRulesFile(path) {
			out = append(out, path)
		}
	}
	return out, nil
}

// isRulesFile reports a file given with -spec. It may stand beside the code, but
// its author leaves it out of the package.
func isRulesFile(path string) bool {
	abs, _ := filepath.Abs(path)
	for _, spec := range strings.Split(sidecarSpecFlag, ",") {
		if given, _ := filepath.Abs(strings.TrimSpace(spec)); strings.TrimSpace(spec) != "" && given == abs {
			return true
		}
	}
	return false
}

// modulePath is the path the module file of dir gives, "" without such a file.
func modulePath(dir string) (string, error) {
	mod, err := gnomod.ParseDir(dir)
	if errors.Is(err, gnomod.ErrNoModFile) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("unsupported: the module file of %s, which the VM cannot read either: %w", dir, err)
	}
	return mod.Module, nil
}

// pathLine is the path a file's own `// PKGPATH:` line gives, or "". The VM
// goes by that line in a file test only; elsewhere it stands above the package
// clause and is a word to this tool.
func pathLine(name, src string) string {
	if isFileTest(name) {
		dirs, _ := vmtest.ParseDirectives(strings.NewReader(src))
		return dirs.FirstDefault(vmtest.DirectivePkgPath, "")
	}
	for _, line := range strings.Split(src, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "package ") {
			return ""
		}
		if comment, ok := strings.CutPrefix(line, "//"); ok {
			if path, ok := strings.CutPrefix(strings.TrimPrefix(comment, " "), "PKGPATH:"); ok {
				return strings.TrimSpace(path)
			}
		}
	}
	return ""
}

// packagePath is the path of the package the named files are loaded as, ""
// when nothing says it: their `// PKGPATH:` lines and the module file beside
// them, which must agree. Only the lines count in a -realms folder, and only
// its own line for a file test.
func packagePath(paths []string, srcs []string) (string, error) {
	home, from := "", ""
	for i, p := range paths {
		got := pathLine(filepath.Base(p), srcs[i])
		if home != "" && got != "" && got != home {
			return "", fmt.Errorf("unsupported: %s says the package is %s, and %s says %s", from, home, filepath.Base(p), got)
		}
		if got != "" {
			home, from = got, filepath.Base(p)
		}
	}
	if len(paths) == 0 || isFileTest(filepath.Base(paths[0])) {
		return home, nil
	}
	if abs, _ := filepath.Abs(paths[0]); realmFileSet[abs] {
		return home, nil
	}
	mod, err := modulePath(filepath.Dir(paths[0]))
	if home != "" && mod != "" && mod != home {
		return "", fmt.Errorf("unsupported: %s says the package is %s, and its module file says %s, which is what the VM goes by", from, home, mod)
	}
	if home == "" {
		home = mod
	}
	return home, err
}

// onePackage is why the files of one run cannot be loaded as one package: two
// package names, or two paths.
func onePackage(paths []string, raws [][]byte) error {
	srcs := make([]string, len(raws))
	for i, raw := range raws {
		srcs[i] = string(raw)
		if name, first := packageName(raw), packageName(raws[0]); name != first {
			return fmt.Errorf("unsupported: %s is of package %s and %s of package %s, and the VM loads a folder as one package",
				filepath.Base(paths[0]), first, filepath.Base(paths[i]), name)
		}
	}
	_, err := packagePath(paths, srcs)
	return err
}
