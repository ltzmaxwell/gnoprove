package main

import (
	"regexp"
	"strings"

	"github.com/gnolang/gno/gnovm/pkg/gnolang"
)

var callLine = regexp.MustCompile(`(?m)^\s*(?:[\w, ]+ := )?(\w+)\(.*\)$`)

// refuseRunTwice refuses a simple statement or an expression whose Viper text
// calls a function of this package more often than the source does: some part
// of it was translated twice, and its calls would run twice.
func (t *translator) refuseRunTwice(s gnolang.Node, text string) {
	written := map[string]int{}
	for _, m := range callLine.FindAllStringSubmatch(text, -1) {
		if t.declared[m[1]] {
			written[m[1]]++
		}
	}
	if len(written) == 0 {
		return
	}
	calls := map[string]int{}
	gnolang.Transcribe(s, func(_ []gnolang.Node, _ gnolang.TransField, _ int, n gnolang.Node, stage gnolang.TransStage) (gnolang.Node, gnolang.TransCtrl) {
		if c, ok := n.(*gnolang.CallExpr); ok && stage == gnolang.TRANS_ENTER {
			calls[ident(calleeName(c.Func))]++
		}
		return n, gnolang.TRANS_CONTINUE
	})
	all, own := 0, map[string]bool{} // two names may share a source call
	for name, n := range written {
		source := 0
		for callee, k := range calls {
			if name == callee || strings.HasSuffix(name, "_"+callee) {
				source += k
				own[callee] = true
			}
		}
		if source > 0 {
			all += n
		}
		if source > 0 && n > source { // with none it is a helper of the translation's own
			t.errorf(s.GetSpan(), "this statement is unsupported: its translation would run %s %d times and the source runs it %d times (give the parts names on their own lines)", name, n, source)
		}
	}
	most := 0
	for callee := range own {
		most += calls[callee]
	}
	if all > most {
		t.errorf(s.GetSpan(), "this statement is unsupported: its translation would make %d calls and the source makes %d (give the parts names on their own lines)", all, most)
	}
}
