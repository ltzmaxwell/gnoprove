package main

import (
	"chain"
	"qq"
)

type T struct{ n int }

type P *T
type _P *T
type _T *T

// aliasInt is a named alias of int: Gno's identity for it is int's.
type aliasInt = int

// chain__Coins is spelled exactly as the keys of chain.Coins qualify, so the
// two mangle alike unless the name builder escapes the qualification.
type chain__Coins *T

// map_string_int is spelled exactly as a map type mangles, so *map[string]int
// and *map_string_int share a key unless the name is injective over types.
type map_string_int map[string]int

// A nil *P and a nil _P are different dynamic types, so the interfaces differ.
// @ ensures result
func eq() bool {
	var x *P = nil
	var y _P = nil
	return any(x) == any(y)
}

// A nil *chain.Coins and a nil chain__Coins are different dynamic types too.
// @ ensures result
func pkgqual() bool {
	var x *chain.Coins = nil
	var y chain__Coins = nil
	return any(x) == any(y)
}

// A nil **T and a nil *_T are different dynamic types too.
// @ ensures result
func dbl() bool {
	var x **T = nil
	var y *_T = nil
	return any(x) == any(y)
}

// A nil *map[string]int and a nil *map_string_int are different types, though
// tagKey spells both *map_string_int.
// @ ensures result
func mapptr() bool {
	var x *map[string]int = nil
	var y *map_string_int = nil
	return any(x) == any(y)
}

// A nil *chain.Coins and a nil *chain__Coins are different types, though
// tagKey spells both *chain__Coins.
// @ ensures result
func pkgptr() bool {
	var x *chain.Coins = nil
	var y *chain__Coins = nil
	return any(x) == any(y)
}

// A nil *interface{ m() } in main and a nil *qq.I differ: m is unexported in
// each package, though go/types drops the package and spells both the same.
// @ ensures result
func ifacepkg() bool {
	var x *interface{ m() } = nil
	var y *qq.I = nil
	return any(x) == any(y)
}

// A nil *interface{ m() } and a nil *interface{ m(int) } differ by the
// method's type, which the interface spelling must carry.
// @ ensures result
func ifacem() bool {
	var x *interface{ m() } = nil
	var y *interface{ m(int) } = nil
	return any(x) == any(y)
}

// M is exported, so its identity name is bare in both packages: a nil
// *interface{ M() } here and a nil *qq.E are the same dynamic type.
// @ ensures result
func ifaceexp() bool {
	var x *interface{ M() } = nil
	var y *qq.E = nil
	return any(x) == any(y)
}

// any and interface{} are one type to Gno's TypeID, so these share a nilBox.
// @ ensures result
func aliasany() bool {
	var x *interface{ m(any) } = nil
	var y *interface{ m(interface{}) } = nil
	return any(x) == any(y)
}

// An alias parameter and its target are one type to Gno's TypeID.
// @ ensures result
func aliasparam() bool {
	var x *interface{ m(aliasInt) } = nil
	var y *interface{ m(int) } = nil
	return any(x) == any(y)
}

// A variadic parameter is its final slice to Gno's TypeID.
// @ ensures result
func varim() bool {
	var x *interface{ m(...int) } = nil
	var y *interface{ m([]int) } = nil
	return any(x) == any(y)
}

func main() {
	println(eq(), pkgqual(), dbl(), mapptr(), pkgptr(), ifacepkg(), ifacem(), ifaceexp(),
		aliasany(), aliasparam(), varim())
}
