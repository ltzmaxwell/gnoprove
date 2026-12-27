// PKGPATH: gno.land/r/demo/other
package other

import "gno.land/p/demo/thru"

var box = &thru.Box{V: 1}

func Get() *thru.Box { return box }

var ints = []int{1}
var text = []byte("a")

func Ints() []int  { return ints }
func Text() []byte { return text }

func Twin(cur realm, b *thru.Box) int { return (*thru.Twin)(b).V }

var ref = thru.Ref{box}
var row = thru.Row{box}
var emb = thru.Emb{ref}

func Ref() thru.Ref   { return ref }
func RefP() *thru.Ref { return &ref }
func Row() thru.Row   { return row }
func Emb() thru.Emb   { return emb }

var embp = thru.EmbP{&ref}

func EmbR() *thru.Emb { return &emb }
func EmbP() thru.EmbP { return embp }
