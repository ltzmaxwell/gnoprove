package main

// What an outsider's call is taken to bring, read off the finished file. No call
// inside the run checks a requires of an exported function, so each ticket
// through a parameter must stand in a printed premise; this asks the text itself.

import (
	"go/token"
	"go/types"
	"maps"
	"math/big"
	"slices"
	"strings"

	"github.com/gnolang/gno/gnovm/pkg/gnolang"
)

// entryHead is an entry's Gno signature, its parameters by their Viper names,
// and the one it is proved for twice: as the package's own object and as another.
type entryHead struct {
	sig    *types.Signature
	params map[string]*types.Var
	split  string
}

func (t *translator) noteEntryHead(fd *gnolang.FuncDecl, names map[string]string) {
	e := entryHead{sig: t.signatureOf(fd), params: map[string]*types.Var{}}
	if e.sig == nil {
		return
	}
	if split := t.heldParams(fd); len(split) == 1 && paramCount(e.sig) == 1 {
		e.split = split[0].gno
	}
	vars := []*types.Var{e.sig.Recv()}
	for v := range e.sig.Params().Variables() {
		vars = append(vars, v)
	}
	for viper, gno := range names {
		if i := slices.IndexFunc(vars, func(v *types.Var) bool { return v != nil && v.Name() == gno }); i >= 0 {
			e.params[viper] = vars[i]
		}
	}
	if t.entries == nil {
		t.entries = map[string]entryHead{}
	}
	t.entries[t.declName(fd)] = e
}

// unnamedTickets is a fault for each ticket through a parameter that an exported
// function of the file vpr asks an outsider for, if it takes the place for apart
// from another and no premise says so.
func unnamedTickets(vpr string, t *translator) []string {
	if t.safety || t.ti == nil || t.ti.pkg == nil {
		return nil
	}
	preds := map[string]bool{"acc": true}
	for _, m := range predDeclRe.FindAllStringSubmatch(vpr, -1) {
		preds[m[1]] = true
	}
	var faults []string
	methods, _ := scanViperMethodBodies(vpr)
	for _, m := range methods {
		who, e := t.gnoNames[m.name], t.entries[m.name]
		if !exported(who) || e.sig == nil {
			continue
		}
		asked := ticketsThrough(m.header, preds)
		for _, viper := range slices.Sorted(maps.Keys(asked)) {
			p := e.params[viper]
			if p == nil || e.split == p.Name() {
				continue
			}
			if why := t.takenApart(who, p, asked[viper], e, asked); why != "" && !t.saidApart(who, p.Name(), why == inState) {
				faults = append(faults, "who calls "+who+" brings "+asked[viper].text+", taken for no part of "+why+", and no premise names "+p.Name())
			}
		}
	}
	return faults
}

// inState: p may be, or lead to, something the package's variables hold.
const inState = "the package's state"

// asking is what a method head asks for through one name: a ticket's text, and
// the largest share it asks of one place.
type asking struct {
	text  string
	share *big.Rat
}

// ticketsThrough is what the method head asks for through each name; a package
// variable's own slot is not a ticket through it.
func ticketsThrough(head string, preds map[string]bool) map[string]asking {
	toks := specTokens(head)
	out := map[string]asking{}
	asks := false
	for i := 0; i < len(toks); i++ {
		switch toks[i].lit {
		case "requires":
			asks = true
		case "ensures", "decreases":
			asks = false
		}
		if !asks || !preds[toks[i].lit] || i+1 >= len(toks) || toks[i+1].tok != token.LPAREN {
			continue
		}
		text := head[toks[i].pos:closeParen(head, toks[i+1].end)]
		end, share := toks[i].pos+len(text), big.NewRat(1, 1)
		if args := splitViperList(text[strings.IndexByte(text, '(')+1 : len(text)-1]); toks[i].lit == "acc" && len(args) == 2 {
			if by := strings.TrimSpace(args[1]); by == "wildcard" {
				share = new(big.Rat)
			} else if r, ok := new(big.Rat).SetString(by); ok {
				share = r
			}
		}
		for from := i; i+1 < len(toks) && toks[i+1].end <= end; {
			i++
			name := toks[i].lit
			global := strings.HasPrefix(name, "glob_")
			own := i == from+6 && i+1 < len(toks) && toks[i+1].tok != token.PERIOD // acc(globals().glob_g)
			if global && !own || !global && bareAt(toks, i) {
				if was := out[name].share; was == nil || was.Cmp(share) <= 0 {
					out[name] = asking{text, share}
				}
			}
		}
	}
	return out
}

// takenApart says what the proof takes p for apart from, "" for nothing: a
// value the package or another parameter holds whole may have p's place in it,
// and shares of one place summing above whole contradict each other. A
// parameter that a premise already sets apart from all else does not count.
func (t *translator) takenApart(who string, p *types.Var, by asking, e entryHead, asked map[string]asking) string {
	var own sharing
	own.add(p.Type(), asCopy)
	if len(own.ptrs)+len(own.lists)+len(own.maps) == 0 && !own.unknown {
		return "" // a number or a text leads nowhere: what it picks out is another name's
	}
	sum, state := new(big.Rat).Set(by.share), false
	for _, name := range t.ti.pkg.Scope().Names() {
		if g, ok := t.ti.pkg.Scope().Lookup(name).(*types.Var); ok {
			var held sharing
			if held.add(g.Type(), asPart); own.meets(&held) {
				return inState
			}
			if a, ok := asked[globalField(name)]; ok && own.leadsWith(&held) && !t.confinedGlobal(name) {
				sum, state = sum.Add(sum, a.share), true
			}
		}
	}
	beside := false
	for viper, q := range e.params {
		if q == p || t.saidApart(who, q.Name(), true) {
			continue
		}
		var held sharing
		held.add(q.Type(), asCopy)
		if a, ok := asked[viper]; ok && own.leadsWith(&held) {
			sum.Add(sum, a.share)
			beside = beside || own.meets(&held)
		}
	}
	switch over := sum.Cmp(big.NewRat(1, 1)) > 0; {
	case over && state:
		return inState
	case over || beside:
		return "another parameter"
	}
	return ""
}

// saidApart: a premise says that who's parameter p is apart from the package's
// state, or, where state is not set, from another parameter.
func (t *translator) saidApart(who, p string, state bool) bool {
	for _, line := range t.premises {
		line, ok := strings.CutPrefix(line, "separation: ")
		if !ok {
			continue
		}
		if names, ok := strings.CutSuffix(line, " assumed disjoint from package state and from the other permissions of "+who); ok && slices.Contains(strings.Split(names, ", "), p) {
			return true
		}
		if pair, by, ok := strings.Cut(line, "assumed by "+who); !state && ok && (by == "" || by[0] == ' ') {
			toks := specTokens(pair)
			for i := range toks {
				if toks[i].lit == p && bareAt(toks, i) {
					return true
				}
			}
		}
	}
	return false
}
