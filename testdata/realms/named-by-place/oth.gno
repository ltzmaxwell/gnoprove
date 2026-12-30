// PKGPATH: gno.land/r/demo/oth
package oth

type L []int

var S = []int{1, 2}

var NS = L{1, 2}

var M = map[string]int{"a": 1}

type Name string

func (Name) String() string { return "n" }

type Id string

func (Id) Own() Next { return "" }

type Next string

func (Next) Get() []int { return S }

var N Name = "a"

var I Id = "a"
