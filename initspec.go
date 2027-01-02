package main

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// generateSidecarSpec parses the target .gno file (or package directory) and
// writes a ready-to-edit companion .spec.gno skeleton to w.
//
// The generated file uses valid Gno/Go syntax (bodyless function/method stubs
// matched by name via -spec), lists detected package-level globals as starter
// invariant hints, and parses cleanly with parseSidecarFile right out of the box.
func generateSidecarSpec(input, specOutPath string, w io.Writer) error {
	paths, err := inputFiles(input)
	if err != nil {
		return err
	}
	if len(paths) == 0 {
		return fmt.Errorf("no .gno files in %s", input)
	}

	type globalHint struct {
		name string
		typ  string
	}
	type funcStub struct {
		sig        string
		name       string
		exported   bool
		hasReturn  bool
		numReturn  bool
		firstParam string
	}

	var pkgName string
	var globals []globalHint
	var stubs []funcStub
	seenStub := map[string]bool{}

	fset := token.NewFileSet()
	for _, p := range paths {
		raw, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		af, err := parser.ParseFile(fset, p, raw, parser.ParseComments)
		if err != nil {
			return fmt.Errorf("parse %s: %w", p, err)
		}
		if pkgName == "" {
			pkgName = af.Name.Name
		}

		for _, decl := range af.Decls {
			switch d := decl.(type) {
			case *ast.GenDecl:
				if d.Tok != token.VAR {
					continue
				}
				for _, spec := range d.Specs {
					vs, ok := spec.(*ast.ValueSpec)
					if !ok {
						continue
					}
					typStr := ""
					if vs.Type != nil {
						typStr = formatNodeString(fset, vs.Type)
					}
					for _, id := range vs.Names {
						if id.Name == "_" {
							continue
						}
						globals = append(globals, globalHint{name: id.Name, typ: typStr})
					}
				}

			case *ast.FuncDecl:
				if d.Name == nil {
					continue
				}
				name := d.Name.Name
				if name == "_" || name == "init" || name == "main" {
					continue
				}
				key := astFuncDeclKey(d)
				if key == "" || seenStub[key] {
					continue
				}
				seenStub[key] = true

				// Clone FuncDecl without its body and doc comments to print a clean stub.
				stubDecl := &ast.FuncDecl{
					Recv: d.Recv,
					Name: d.Name,
					Type: d.Type,
				}
				sig := strings.TrimSpace(formatNodeString(fset, stubDecl))
				hasRet := d.Type.Results != nil && len(d.Type.Results.List) > 0
				numRet := false
				if hasRet && len(d.Type.Results.List) == 1 && len(d.Type.Results.List[0].Names) <= 1 {
					rt := formatNodeString(fset, d.Type.Results.List[0].Type)
					numRet = isNumericTypeName(rt)
				}
				firstParam := ""
				if d.Type.Params != nil {
					for _, f := range d.Type.Params.List {
						pt := formatNodeString(fset, f.Type)
						if pt == "realm" {
							continue
						}
						if len(f.Names) > 0 && f.Names[0].Name != "_" {
							firstParam = f.Names[0].Name
							break
						}
					}
				}
				stubs = append(stubs, funcStub{
					sig:        sig,
					name:       key,
					exported:   ast.IsExported(name),
					hasReturn:  hasRet,
					numReturn:  numRet,
					firstParam: firstParam,
				})
			default:
				unlisted(d, kAny) // no other declaration there is
			}
		}
	}

	if pkgName == "" {
		pkgName = "main"
	}
	specHint := specOutPath
	if specHint == "" {
		base := strings.TrimSuffix(filepath.Base(input), ".gno")
		if base == "" || base == "." {
			base = pkgName
		}
		specHint = base + ".spec.gno"
	}

	var buf bytes.Buffer
	fmt.Fprintf(&buf, "package %s\n\n", pkgName)
	fmt.Fprintf(&buf, "// Companion formal specification for %s.\n", filepath.ToSlash(input))
	fmt.Fprintf(&buf, "// Production .gno files need zero edits; gnoprove attaches these // @ rules by function name.\n")
	fmt.Fprintf(&buf, "//\n")
	fmt.Fprintf(&buf, "// Run:\n")
	fmt.Fprintf(&buf, "//   gnoprove -audit -check-overflow -spec %s %s\n", filepath.ToSlash(specHint), filepath.ToSlash(input))
	fmt.Fprintf(&buf, "//\n")
	fmt.Fprintf(&buf, "// Quick syntax guide (remove the leading `// ` on any rule you want enforced):\n")
	fmt.Fprintf(&buf, "//   // @ invariant <expr>        -- must hold after EVERY function call\n")
	fmt.Fprintf(&buf, "//   // @ preserves <expr>        -- holds on BOTH entry and exit (great for owns(*p) / reads(*p, 1/4))\n")
	fmt.Fprintf(&buf, "//   // @ requires  <expr>        -- precondition that must hold BEFORE the function runs\n")
	fmt.Fprintf(&buf, "//   // @ ensures   <expr>        -- postcondition guaranteed WHEN the function returns (use `result`, `old(x)`)\n")

	if len(globals) > 0 {
		fmt.Fprintf(&buf, "\n// Package-level state invariants (detected globals):")
		for _, g := range globals {
			if isNumericTypeName(g.typ) {
				fmt.Fprintf(&buf, "\n// // @ invariant %s >= 0", g.name)
			} else if g.typ != "" {
				fmt.Fprintf(&buf, "\n//   global %s %s", g.name, g.typ)
			} else {
				fmt.Fprintf(&buf, "\n//   global %s", g.name)
			}
		}
		fmt.Fprintf(&buf, "\n")
	}

	for _, st := range stubs {
		fmt.Fprintf(&buf, "\n")
		if st.firstParam != "" {
			fmt.Fprintf(&buf, "// // @ requires %s >= 0\n", st.firstParam)
		}
		if st.numReturn {
			fmt.Fprintf(&buf, "// // @ ensures  result >= 0\n")
		} else if st.hasReturn {
			fmt.Fprintf(&buf, "// // @ ensures  true // replace with postcondition on `result`\n")
		} else {
			fmt.Fprintf(&buf, "// // @ ensures  true // replace with state postcondition\n")
		}
		fmt.Fprintf(&buf, "%s\n", st.sig)
	}

	_, err = io.WriteString(w, buf.String())
	return err
}

func formatNodeString(fset *token.FileSet, node any) string {
	var b bytes.Buffer
	if err := format.Node(&b, fset, node); err != nil {
		return ""
	}
	return b.String()
}

func isNumericTypeName(t string) bool {
	switch strings.TrimSpace(t) {
	case "int", "int8", "int16", "int32", "int64",
		"uint", "uint8", "uint16", "uint32", "uint64", "byte", "rune":
		return true
	}
	return false
}

// runInitSpec implements `gnoprove -init-spec [-o out.spec.gno] <file-or-dir>`.
func runInitSpec(input, outPath string, stdout io.Writer) error {
	var buf bytes.Buffer
	if err := generateSidecarSpec(input, outPath, &buf); err != nil {
		return err
	}
	if outPath == "" {
		_, err := stdout.Write(buf.Bytes())
		return err
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(outPath, buf.Bytes(), 0o644); err != nil {
		return err
	}
	fmt.Fprintf(stdout, "wrote %s\n", outPath)
	return nil
}
