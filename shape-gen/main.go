// Command shape-gen writes depth-3 type-shape witnesses (T211). Each shape is
// a chain of kinds — ptr, slice, arr, mapv, mapk, field, iface, cyc — wrapping a
// leaf *T (T struct{ X int }). A sibling setter writes X through the shape; a
// witness builds the shape, calls the setter, and claims the cell is still 0.
// A shape with no `iface` must fail the claim with "Postcondition might not
// hold" (the callee may write the cell); a shape with an `iface` (the static
// type is `any` at that position) must be refused, never framed; so must a
// shape with a `cyc` (a self-pointing node whose setter writes 5 hops down,
// T220: a self-referring type behind an opaque call refuses). Output is
// deterministic: run by gen-shapes.sh. One directory per shape holding
// w.gno (witness, translated), set.gno (sibling: T, field types, setter) and
// vm/main.gno (self-contained, `gno run` prints the true answer).
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

var kinds = []string{"ptr", "slice", "arr", "mapv", "mapk", "field", "iface", "cyc"}

func main() {
	out := flag.String("out", "", "output directory")
	foreign := flag.Bool("foreign", false, "put T, field types and setter in an imported package")
	flag.Parse()
	if *out == "" {
		fmt.Fprintln(os.Stderr, "usage: shape-gen [-foreign] -out DIR")
		os.Exit(2)
	}
	var shapes [][]string
	for d := 1; d <= 3; d++ {
		rec(d, nil, &shapes)
	}
	n, forget, refuse := 0, 0, 0
	for _, k := range shapes {
		if !valid(k) {
			continue
		}
		name := strings.Join(k, "_")
		dir := filepath.Join(*out, name)
		if err := os.MkdirAll(filepath.Join(dir, "vm"), 0o755); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		if *foreign {
			libdir := filepath.Join(dir, "p", "gno.land", "p", "t257", "lib")
			if err := os.MkdirAll(libdir, 0o755); err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}
			writeFile(filepath.Join(dir, "w.gno"), foreignWitness(k, name))
			writeFile(filepath.Join(libdir, "lib.gno"), foreignLib(k, name))
			writeFile(filepath.Join(dir, "vm", "main.gno"), foreignVM(k, name))
		} else {
			writeFile(filepath.Join(dir, "w.gno"), witness(k, name))
			writeFile(filepath.Join(dir, "set.gno"), setter(k, name))
			writeFile(filepath.Join(dir, "vm", "main.gno"), vmMain(k, name))
		}
		n++
		if ifaceCount(k) > 0 || count(k, "cyc") > 0 {
			refuse++
		} else {
			forget++
		}
	}
	fmt.Printf("shape-gen: %d shapes (%d forget, %d refuse)\n", n, forget, refuse)
}

func rec(depth int, prefix []string, out *[][]string) {
	if depth == 0 {
		*out = append(*out, append([]string(nil), prefix...))
		return
	}
	for _, k := range kinds {
		rec(depth-1, append(prefix, k), out)
	}
}

func ifaceCount(k []string) int { return count(k, "iface") }

func count(k []string, kind string) int {
	n := 0
	for _, s := range k {
		if s == kind {
			n++
		}
	}
	return n
}

// valid drops shapes that are not real Gno: a chain of two `any`s is
// degenerate, and a map key must be comparable (a slice, map or an `any`
// holding one is not).
func valid(kinds []string) bool {
	if ifaceCount(kinds) > 1 || count(kinds, "cyc") > 1 {
		return false
	}
	for i, k := range kinds {
		if k == "mapk" && !comparable(kinds[i+1:]) {
			return false
		}
	}
	return true
}

// comparable reports whether kinds[0..] (the leaf *T when empty) is a valid
// map key: a pointer is always comparable, an array, struct field or `any` is
// comparable when its element is, a slice or map never is.
func comparable(kinds []string) bool {
	if len(kinds) == 0 {
		return true
	}
	switch kinds[0] {
	case "ptr", "cyc":
		return true
	case "arr", "field", "iface":
		return comparable(kinds[1:])
	case "slice", "mapv", "mapk":
		return false
	}
	return false
}

func writeFile(path, body string) {
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// declType is the declared Go type of kinds[0..] (outermost first) wrapping
// *T, with an `iface` rendered as `any`. off is the absolute position of
// kinds[0] in the full shape, so a field at slice index j is named H(off+j).
// Pure, so it may be called repeatedly. q qualifies T, H and C ("" in-package,
// "lib." from the witness).
func declType(kinds []string, off int, q string) string {
	t := "*" + q + "T"
	for i := len(kinds) - 1; i >= 0; i-- {
		switch kinds[i] {
		case "ptr":
			t = "*" + t
		case "slice":
			t = "[]" + t
		case "arr":
			t = "[2]" + t
		case "mapv":
			t = "map[string]" + t
		case "mapk":
			t = "map[" + t + "]int"
		case "field":
			t = q + "H" + strconv.Itoa(off+i)
		case "iface":
			t = "any"
		case "cyc":
			t = "*" + q + "C" + strconv.Itoa(off+i)
		}
	}
	return t
}

// fieldDecls are the named struct types a shape's field kinds need, each with
// its declared inner type (which is `any` when a nested iface sits inside).
func fieldDecls(kinds []string) []string {
	var out []string
	for i := range kinds {
		if kinds[i] == "field" {
			out = append(out, fmt.Sprintf("type H%d struct{ V %s }", i, declType(kinds[i+1:], i+1, "")))
		}
		if kinds[i] == "cyc" {
			out = append(out, fmt.Sprintf("type C%d struct {\n\tN *C%d\n\tV %s\n}", i, i, declType(kinds[i+1:], i+1, "")))
		}
	}
	return out
}

// build constructs the argument from the leaf pointer p, innermost kind out.
// Every step lands in a fresh variable so & and composite literals compose.
func build(kinds []string, q string) (stmts []string, arg string) {
	e, t := "p", "*"+q+"T"
	n := 0
	for i := len(kinds) - 1; i >= 0; i-- {
		v := fmt.Sprintf("w%d", n)
		n++
		switch kinds[i] {
		case "ptr":
			stmts = append(stmts, v+" := "+e)
			e, t = "&"+v, "*"+t
		case "slice":
			stmts = append(stmts, v+" := []"+t+"{"+e+"}")
			e, t = v, "[]"+t
		case "arr":
			stmts = append(stmts, v+" := [2]"+t+"{"+e+"}")
			e, t = v, "[2]"+t
		case "mapv":
			stmts = append(stmts, v+" := map[string]"+t+`{"k": `+e+"}")
			e, t = v, "map[string]"+t
		case "mapk":
			stmts = append(stmts, v+" := map["+t+"]int{"+e+": 0}")
			e, t = v, "map["+t+"]int"
		case "field":
			stmts = append(stmts, v+" := "+q+"H"+strconv.Itoa(i)+"{V: "+e+"}")
			e, t = v, q+"H"+strconv.Itoa(i)
		case "iface":
			stmts = append(stmts, v+" := any("+e+")")
			e, t = v, "any"
		case "cyc":
			// a chain of six nodes; only the last holds the inner value
			c := q + "C" + strconv.Itoa(i)
			stmts = append(stmts, v+"_0 := &"+c+"{V: "+e+"}")
			for h := 1; h <= 5; h++ {
				stmts = append(stmts, fmt.Sprintf("%s_%d := &%s{N: %s_%d}", v, h, c, v, h-1))
			}
			e, t = v+"_5", "*"+c
		}
	}
	return stmts, e
}

// write emits the statements that reach the leaf *T from the argument a and
// set X. off is the absolute position of kinds[0]. A map key is read through
// a range loop; an interface is asserted to its statically-known concrete
// type.
func write(kinds []string, off int, a string) []string {
	if len(kinds) == 0 {
		return []string{a + ".X = 7"}
	}
	switch kinds[0] {
	case "ptr":
		return write(kinds[1:], off+1, "(*"+a+")")
	case "slice":
		return write(kinds[1:], off+1, a+"[0]")
	case "arr":
		return write(kinds[1:], off+1, a+"[0]")
	case "mapv":
		return write(kinds[1:], off+1, a+`["k"]`)
	case "field":
		return write(kinds[1:], off+1, a+".V")
	case "iface":
		return write(kinds[1:], off+1, a+".("+declType(kinds[1:], off+1, "")+")")
	case "cyc":
		return write(kinds[1:], off+1, a+".N.N.N.N.N.V")
	case "mapk":
		body := write(kinds[1:], off+1, "k")
		return append([]string{"for k := range " + a + " {"}, append(body, "}")...)
	}
	return nil
}

// witness is w.gno: the function under test, translated alone while set.gno is
// discovered as a contract-less sibling.
func witness(kinds []string, name string) string {
	stmts, arg := build(kinds, "")
	var b strings.Builder
	b.WriteString("package shape\n\n")
	b.WriteString("// @ ensures res0 == 0\n")
	b.WriteString("func shape_" + name + "() int {\n")
	b.WriteString("\tp := &T{}\n")
	for _, s := range stmts {
		b.WriteString("\t" + s + "\n")
	}
	b.WriteString("\tSet_" + name + "(" + arg + ")\n")
	b.WriteString("\treturn p.X\n")
	b.WriteString("}\n")
	return b.String()
}

// setter is set.gno: T, the field types and the sibling body that writes X.
func setter(kinds []string, name string) string {
	var b strings.Builder
	b.WriteString("package shape\n\n")
	b.WriteString("type T struct {\n\tX int\n}\n\n")
	for _, d := range fieldDecls(kinds) {
		b.WriteString(d + "\n")
	}
	b.WriteString("\n")
	b.WriteString("// Set_" + name + " writes X through the shape; a caller with no body\n")
	b.WriteString("// must not keep the cell's old value.\n")
	b.WriteString("func Set_" + name + "(a " + declType(kinds, 0, "") + ") {\n")
	for _, s := range write(kinds, 0, "a") {
		b.WriteString("\t" + s + "\n")
	}
	b.WriteString("}\n")
	return b.String()
}

// vmMain is a self-contained package main that runs the shape on the VM and
// prints p.X, which must be 7: the setter really writes through the shape.
func vmMain(kinds []string, name string) string {
	stmts, arg := build(kinds, "")
	var b strings.Builder
	b.WriteString("package main\n\n")
	b.WriteString("type T struct {\n\tX int\n}\n\n")
	for _, d := range fieldDecls(kinds) {
		b.WriteString(d + "\n")
	}
	b.WriteString("\n")
	b.WriteString("func Set_" + name + "(a " + declType(kinds, 0, "") + ") {\n")
	for _, s := range write(kinds, 0, "a") {
		b.WriteString("\t" + s + "\n")
	}
	b.WriteString("}\n\n")
	b.WriteString("func main() {\n")
	b.WriteString("\tp := &T{}\n")
	for _, s := range stmts {
		b.WriteString("\t" + s + "\n")
	}
	b.WriteString("\tSet_" + name + "(" + arg + ")\n")
	b.WriteString("\tprintln(p.X)\n")
	b.WriteString("}\n")
	return b.String()
}

// foreignWitness is w.gno with T, the field types and the setter imported from
// a separate package, so the setter call is a contract-less foreign call.
func foreignWitness(kinds []string, name string) string {
	stmts, arg := build(kinds, "lib.")
	var b strings.Builder
	b.WriteString("package shape\n\n")
	b.WriteString("import \"gno.land/p/t257/lib\"\n\n")
	b.WriteString("// @ ensures res0 == 0\n")
	b.WriteString("func shape_" + name + "() int {\n")
	b.WriteString("\tp := &lib.T{}\n")
	for _, s := range stmts {
		b.WriteString("\t" + s + "\n")
	}
	b.WriteString("\tlib.Set_" + name + "(" + arg + ")\n")
	b.WriteString("\treturn p.X\n")
	b.WriteString("}\n")
	return b.String()
}

// foreignLib is the imported package: T, the field types and the setter.
func foreignLib(kinds []string, name string) string {
	var b strings.Builder
	b.WriteString("package lib\n\n")
	b.WriteString("type T struct {\n\tX int\n}\n\n")
	for _, d := range fieldDecls(kinds) {
		b.WriteString(d + "\n")
	}
	b.WriteString("\n")
	b.WriteString("// Set_" + name + " writes X through the shape; a caller with no body\n")
	b.WriteString("// must not keep the cell's old value.\n")
	b.WriteString("func Set_" + name + "(a " + declType(kinds, 0, "") + ") {\n")
	for _, s := range write(kinds, 0, "a") {
		b.WriteString("\t" + s + "\n")
	}
	b.WriteString("}\n")
	return b.String()
}

// foreignVM is a package main that imports the same package and runs the shape
// on the VM, printing p.X.
func foreignVM(kinds []string, name string) string {
	stmts, arg := build(kinds, "lib.")
	var b strings.Builder
	b.WriteString("package main\n\n")
	b.WriteString("import \"gno.land/p/t257/lib\"\n\n")
	b.WriteString("func main() {\n")
	b.WriteString("\tp := &lib.T{}\n")
	for _, s := range stmts {
		b.WriteString("\t" + s + "\n")
	}
	b.WriteString("\tlib.Set_" + name + "(" + arg + ")\n")
	b.WriteString("\tprintln(p.X)\n")
	b.WriteString("}\n")
	return b.String()
}
