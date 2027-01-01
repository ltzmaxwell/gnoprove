package main

import (
	"fmt"
	"math/rand"
	"regexp"
	"strings"
)

// Twists are the short pieces of code inside the tested range that a
// translation gets wrong most easily: each is a shape that a past wrong proof
// had (fp/LIST), or its neighbour. What a twist finds out goes into zz, and zz
// into a result. $a is a new name, # a small number, ## one of 10 to 99.
var twists = []string{
	// What runs first, and what a list of assignments reads late.
	"$t := &Q{x: #, y: #}\n$t.x = renew($t)\nzz += $t.x*100 + $t.y",
	"$t := &Q{x: #}\n$t.y = tick($t) + $t.cnt\nzz += $t.y",
	"$t := &Q{x: #}\n$a, $b := $t.cnt, tick($t)\nzz += $a*10 + $b",
	"$t := &Q{x: #}\n$a, $b := *$t, renew($t)\nzz += $a.x*10 + $b",
	"$t := &Q{x: #}\nvar $a, $b = *$t, tick($t)\nzz += $a.cnt*10 + $b",
	"$t := &Q{x: #}\n$a, $b := val($t), renew($t)\nzz += $a.X*10 + $b",
	"$t := &Q{x: #}\n$a := tick($t)*10 + tick($t)\nzz += $a",
	"$l := append([]int{#}, #, ##)\nzz += $l[0] + $l[1]*10 + $l[2]*100",
	"$l := []int{#, #}\n$l = append($l[:1], $l[1]+1, $l[0], ##)\nzz += $l[0] + $l[1]*10 + $l[2]*100 + len($l)",
	"$t := &Q{x: #}\n$l := append([]int{}, tick($t), $t.cnt, tick($t))\nzz += $l[0] + $l[1]*10 + $l[2]*100",
	"var $l []R\n$l = append($l, R{#, #}, R{X: #})\n$l = append($l, $l[1])\nzz += $l[0].X + $l[1].X*10 + $l[2].Y*100 + $l[2].X",
	"$t := &Q{x: #}\n$a := $t.cnt + tick($t)*10 + $t.cnt*100\nzz += $a",
	"$t := &Q{x: #}\n$a := []int{tick($t), $t.cnt, tick($t)}\nzz += $a[0] + $a[1]*10 + $a[2]*100",
	"$t := &Q{x: #}\n$a := R{Y: tick($t), X: tick($t)}\nzz += $a.X*10 + $a.Y",
	"$t := &Q{x: #}\n$a := map[int]int{tick($t): tick($t), 7: tick($t)}\nzz += $a[1]*100 + $a[2]*10 + $a[7]",
	"$t := &Q{x: #, y: #}\n$t.x, $t.y = $t.y, $t.x\nzz += $t.x*10 + $t.y",
	"$t := &Q{x: #}\n$t.x, $t.y = tick($t), $t.cnt\nzz += $t.x*10 + $t.y",
	"$l, $m := []int{#, #}, []int{#, #}\n$l, $l[0] = $m, ##\nzz += $l[0]*10 + $m[0]",
	"$l := []int{#, #, #}\n$i := 0\n$i, $l[$i] = 2, ##\nzz += $l[0] + $l[2]*100 + $i",
	"$l := []int{#, #, #}\n$i := 1\n$l[$i], $i = ##, 2\nzz += $l[1] + $l[2]*100 + $i",
	"$l := []int{#, #, #}\n$l[0], $l[1], $l[2] = $l[2], $l[0], $l[1]\nzz += $l[0] + $l[1]*10 + $l[2]*100",
	"$l := []int{1, 2, 0}\n$l[$l[0]], $l[0] = ##, 2\nzz += $l[0] + $l[1]*10 + $l[2]*1000",
	"$v := R{#, #}\n$v.X, $v.Y = $v.Y, $v.X+1\nzz += $v.X*10 + $v.Y",
	"$v := R{#, #}\n$v = R{$v.Y, $v.X}\nzz += $v.X*10 + $v.Y",
	"$v := R{#, #}\n$p := &$v\n*$p = R{#, $v.X}\nzz += $v.X*10 + $p.Y",
	"$v := R{#, #}\n$p := &$v\n$v = R{#, $v.X}\nzz += $p.X*10 + $v.Y",
	"$v := R{#, #}\n$p := &$v\n$v, $p.X = R{#, #}, ##\nzz += $v.X*10 + $p.Y",
	"$v := R{#, #}\n$p := &$v\nvar $w R\n$p.X, $w = ##, *$p\nzz += $v.X*10 + $w.X",
	"$v, $w := R{#, #}, R{#, #}\n$p := &$v\n$v, $w = $w, $v\nzz += $p.X*100 + $w.X*10 + $w.Y",
	"$n := &L{x: #, next: &L{x: #, next: &L{x: #}}}\n$p := $n.next\n$p.x = ##\nzz += $n.x + $n.next.x*10 + $p.next.x",
	"$n := &L{x: #, next: &L{x: #}}\n$n.next.x, $n.x = $n.x, $n.next.x\nzz += $n.x*10 + $n.next.x",
	"$a, $b := #, #\n$a, $b = $b, $a+$b\n$a, $b = $b, $a+$b\nzz += $a*100 + $b",
	"$x, $y := two(#)\n$y, $x = two($x + $y)\nzz += $x*10 + $y",
	"$t := &Q{x: #}\n$t.x, $t.y = two(tick($t))\nzz += $t.x*10 + $t.y + $t.cnt*1000",
	"$l := []int{#, #}\n$l[0], $l[1] = two($l[1])\nzz += $l[0]*10 + $l[1]",
	"$m := map[string]int{\"a\": #}\n$m[\"a\"], $m[\"b\"] = two($m[\"a\"])\nzz += $m[\"a\"]*10 + $m[\"b\"] + len($m)*1000",
	"$s := \"a\"\n$s += pre($s, \"b\") + $s\nif $s == \"abaa\" {\n\tzz += 5\n}\nzz += len($s)",
	"$t := Q{x: #, y: #}\n$t.x = renew(&$t)\nzz += $t.x*100 + $t.y",
	"$t := &Q{x: #}\n$a, _ := val($t), renew($t)\nzz += $a.X*10 + $t.x",
	"$t := &Q{x: #}\n$a, $b := $t.Get(), $t.Add(3)\nzz += $a.Y*10 + $b",
	"$a, $b := [2]int{#, #}, [2]int{#, #}\n$a, $a[0] = $b, ##\nzz += $a[0]*10 + $a[1]",
	"$a := [2]int{#, #}\n$a[0], $a = ##, [2]int{#, $a[0]}\nzz += $a[0]*100 + $a[1]",
	"$v := R{#, #}\n$v, $v.X = R{#, #}, ##\nzz += $v.X*10 + $v.Y",
	"$n := #\n$m := map[int]int{$n: ##, $n + 1: #}\nzz += $m[$n]*10 + $m[$n+1] + len($m)",
	"X := #\n$v := R{X: X + 1, Y: X}\nzz += $v.X*10 + $v.Y",

	// A place whose call may run twice, or not at all.
	"$t := &Q{}\nfreshMap($t)[tick($t)]++\nzz += $t.cnt",
	"$t := &Q{}\nfreshMap($t)[tick($t)] = tick($t)\nzz += $t.cnt",
	"$t := &Q{}\n$p := &freshH($t).k\n*$p = ##\nzz += $t.cnt*100 + *$p",
	"$t := &Q{}\nfreshH($t).k++\nfreshH($t).k = tick($t)\nzz += $t.cnt",
	"$t := &Q{}\nif freshH($t).m.IsNil() {\n\tzz += 10\n}\nzz += $t.cnt",
	"$t := &Q{}\nif freshH($t).n.Nil() {\n\tzz += 10\n}\nzz += $t.cnt",
	"$t := &Q{}\nfor $i := 0; $i < 2; freshMap($t)[1]++ {\n\t$i++\n}\nzz += $t.cnt",
	"$t := &Q{}\nfor $i := 0; $i < 2; freshH($t).k++ {\n\t$i++\n\tif $i == 1 {\n\t\tcontinue\n\t}\n}\nzz += $t.cnt",
	"$t := &Q{}\nfor $i := 0; $i < 3; $i += tick($t) {\n\tzz += 10\n}\nzz += $t.cnt",
	"$t := &Q{}\nfor _, $x := range freshList($t) {\n\tzz += $x\n}\nzz += $t.cnt * 100",
	"$t := &Q{}\nzz += freshList($t)[tick($t)-1]*10 + len(freshList($t)) + $t.cnt*100",
	"$t := &Q{}\nfreshList($t)[tick($t)-1]++\nzz += $t.cnt",
	"$h := &H{}\nif $h.m.IsNil() {\n\tzz += 10\n}\nif $h.n.Nil() {\n\tzz += 20\n}\nzz += $h.k",
	"$t := &Q{x: #}\nme($t).x++\nzz += $t.cnt*10 + $t.x",
	"$t := &Q{x: #}\nme($t).x += tick($t)\nzz += $t.cnt*10 + $t.x",
	"$t := &Q{x: #}\n$p := &me($t).x\n*$p += ##\nzz += $t.cnt*100 + $t.x",
	"$t, $l := &Q{x: #}, []int{#, #, #}\n$l[tick($t)]++\nzz += $t.cnt*1000 + $l[1]*10 + $l[2]",
	"$t, $l := &Q{x: #}, []int{#, #, #}\n$l[tick($t)] += tick($t) * 10\nzz += $t.cnt*1000 + $l[1] + $l[2]",
	"$t, $m := &Q{x: #}, map[int]int{1: #, 2: #}\n$m[tick($t)]++\nzz += $t.cnt*1000 + $m[1]*10 + $m[2]",
	"$t, $m := &Q{x: #}, map[int]int{1: #, 2: #}\n$m[tick($t)] *= tick($t)\nzz += $t.cnt*1000 + $m[1]*10 + $m[2]",
	"$t, $a := &Q{x: #}, [3]int{#, #, #}\n$a[tick($t)] -= tick($t)\nzz += $t.cnt*1000 + $a[1]*10 + $a[2]",
	"$t, $l := &Q{x: #}, []int{#, #, #, #}\n$l = $l[tick($t):]\n$p := &$l[tick($t)]\n*$p = ##\nzz += $t.cnt*1000 + len($l)*100 + $l[2]",
	"$t := &Q{x: #}\nif tick($t) > 5 && tick($t) > 0 {\n\tzz += 100\n}\nzz += $t.cnt",
	"$t := &Q{x: #}\nif tick($t) > 0 || tick($t) > 0 {\n\tzz += 100\n}\nzz += $t.cnt",
	"$t := &Q{x: #}\n$b := !(tick($t) == 2) && (tick($t) == 2 || tick($t) == 3)\nif $b {\n\tzz += 100\n}\nzz += $t.cnt",
	"$t := &Q{x: #}\nif $a := tick($t); $a > 5 {\n\tzz += 100\n} else if $b := tick($t); $b == $a+1 {\n\tzz += $b * 10\n}\nzz += $t.cnt",
	"$t := &Q{x: #}\nswitch tick($t) {\ncase tick($t), 1:\n\tzz += 100\ncase tick($t):\n\tzz += 200\n}\nzz += $t.cnt",
	"$t := &Q{x: #}\nswitch {\ncase tick($t) > 2:\n\tzz += 100\ncase tick($t) == 2, tick($t) == 3:\n\tzz += 200\ndefault:\n\tzz += 300\n}\nzz += $t.cnt",
	"$t := &Q{x: #}\nswitch $a := tick($t); $a {\ndefault:\n\tzz += 100\ncase 1:\n\tzz += 200\n\tbreak\ncase 2:\n\tzz += 300\n}\nzz += $t.cnt",
	"$t := &Q{x: #}\n$a := $t.Add(#) + $t.Add(#)*100\nzz += $a + $t.cnt",
	"$t := &Q{cnt: #, x: #}\n$a := $t.Sum()\n$t.x = ##\nzz += $a*10 + $t.Sum()",
	"$t := &Q{x: #}\n_ = tick($t)\n_, _ = tick($t), $t.x\ntick($t)\nzz += $t.cnt",

	// A loop over something that the loop changes.
	"$l := []int{#, #, #}\nfor $i := range $l {\n\t$l = append($l, $i)\n}\nzz += len($l)*100 + $l[len($l)-1]",
	"$l := []int{#, #, #}\nfor _, $x := range $l {\n\t$l = []int{$x, ##}\n}\nzz += $l[0] + len($l)*1000",
	"$l := []int{#, #, #}\n// @ invariant ownsAll($l) && len($l) == 3\nfor $i, $x := range $l {\n\t$l[2] = ##\n\tzz += $x * ($i + 1)\n}\nzz += $l[2]",
	"$a := [3]int{#, #, #}\nfor $i, $x := range $a {\n\t$a[2] = ##\n\tzz += $x * ($i + 1)\n}\nzz += $a[2]",
	"$s := \"abc\"\nfor $i, $c := range $s {\n\t$s = \"z\"\n\tzz += int($c) * ($i + 1)\n}\nzz += len($s)",
	"$s := \"aé\\xffb\"\nfor $i, $c := range $s {\n\tzz += int($c) + $i*1000\n}\nzz += len($s)",
	"$n := 3\nfor $i := 0; $i < $n; $i++ {\n\t$n = 2\n\tzz += 10\n}\nzz += $n",
	"for $i := 0; $i < 6; $i++ {\n\tif $i == 1 {\n\t\tcontinue\n\t}\n\t$i++\n\tzz += $i * 10\n}",
	"$i := 0\nfor $i < 4 {\n\t$i++\n\tif $i == 2 {\n\t\tcontinue\n\t}\n\tif $i == 4 {\n\t\tbreak\n\t}\n\tzz += $i * 10\n}\nzz += $i",
	"$i := ##\nfor $i := 0; $i < 2; $i++ {\n\tzz += $i\n}\nzz += $i",
	"$g, $h := R{#, #}, R{#, #}\n$p := &$g\nfor $i := 0; $i < 2; $p.X = ## {\n\t$i++\n\tif $i == 2 {\n\t\t$p = &$h\n\t\tcontinue\n\t}\n}\nzz += $g.X*100 + $h.X",
	"for $i, $j := 0, 5; $i < $j; $i, $j = $i+1, $j-1 {\n\tzz += $i*10 + $j\n}",
	"$l := []int{#, #, #}\nfor $i := range $l {\n\tswitch $i {\n\tcase 1:\n\t\tcontinue\n\tcase 2:\n\t\tbreak\n\tdefault:\n\t\tzz += 5\n\t}\n\tzz += $i*10 + $l[$i]\n}",
	"$l := []int{#, #}\nvar $i, $x int\nfor $i, $x = range $l {\n\tzz += $x\n}\nzz += $i*100 + $x",
	"$l := []int{#, #, #}\n$k := 0\nfor $k, $l[0] = range $l {\n\tzz += $l[0]\n}\nzz += $k * 100",
	"$m := map[string]int{\"a\": #}\nfor $i := 0; $i < 2; $i++ {\n\t$m[\"b\"] += $i + 1\n\tdelete($m, \"a\")\n}\nzz += len($m)*100 + $m[\"b\"]",
	"$h := &H{l: []int{#, #, #}}\nfor $i, $x := range $h.l {\n\t$h.l = nil\n\tzz += $x * ($i + 1)\n}\nzz += len($h.l)",
	"$h := &H{l: []int{#, #, #}}\nfor _, $x := range $h.l {\n\t$h.l = append($h.l, $x)\n}\nzz += len($h.l)*100 + $h.l[len($h.l)-1]",
	"$l := []int{#, #, #}\nfor _, $x := range $l {\n\t$l := []int{$x, $x}\n\t$l = append($l, 1)\n\tzz += len($l)\n}\nzz += len($l)",

	// A name that hides another one, or comes back into view.
	"if true {\n\tCC := #\n\tzz += CC\n}\nzz += CC * 100",
	"for CC := 0; CC < 3; CC++ {\n\tzz += CC\n}\nzz += CC * 100",
	"for _, CC := range []int{#, #} {\n\tzz += CC\n}\nzz += CC * 100",
	"if CC := #; CC > 2 {\n\tzz += CC\n}\nzz += CC * 100",
	"GG := #\nGG++\nzz += GG*100 + seeGG()",
	"zz += seeGG()*10 + GG + hideGG(#)*100",
	"$a := #\n{\n\t$a := $a + 10\n\t$a++\n\tzz += $a\n}\nzz += $a * 100",
	"$a := #\nif $a := $a + 10; $a > 12 {\n\t$a := \"xyz\"\n\tzz += len($a)\n} else {\n\tzz += $a\n}\nzz += $a * 100",
	"$a := #\nif true {\n\t$a, $b := ##, $a\n\tzz += $a*10 + $b\n}\nzz += $a * 100",
	"$a, $b := #, #\n$a, $c := $b, $a\nzz += $a*100 + $b*10 + $c",
	"{\n\tCC := #\n\tzz += CC\n}\nzz += CC * 100",
	"const $k = ##\n{\n\tconst $k = $k + 1\n\tzz += $k\n}\nzz += $k * 100",
	"const (\n\t$a = iota + #\n\t$b\n\t_\n\t$c\n)\nzz += $a*100 + $b*10 + $c",
	"const $a, $b = 1 << 3, \"xyz\"\nzz += $a*10 + len($b)",
	"switch $a := ##; {\ncase $a > 50:\n\t$a := 1\n\tzz += $a\ndefault:\n\tzz += $a\n}",
	"$l := []int{#, #}\nfor _, $l := range $l {\n\tzz += $l\n}\nzz += len($l)",
	"zz += odd(#)*100 + late(#, #)",
	"zz += named(#)*100 + named(##)",

	// What is shared and what is copied.
	"$l := []int{#, #, #}\n$m := $l[:2]\n$m = append($m, ##)\nzz += $l[2]*10 + len($m)",
	"$l := []int{#, #, #}\n$m := $l[:2:2]\n$m = append($m, ##)\nzz += $l[2]*10 + $m[2]",
	"$l := []int{#, #, #}\n$m := $l[1:]\n$m[0] = ##\nzz += $l[1]*10 + cap($m)",
	"$l := []int{#, #}\n$m := append([]int{}, $l...)\n$m[0] = ##\nzz += $l[0]*100 + $m[0]",
	"$l := make([]int, 2, 5)\n$m := append($l, #)\n$m[0] = ##\nzz += $l[0]*100 + len($l)*10 + cap($l)",
	"$l := []int{#, #, #}\n$c := copy($l[1:], $l)\nzz += $c*1000 + $l[0]*100 + $l[1]*10 + $l[2]",
	"$l := []byte(\"abcd\")\n$c := copy($l, \"xy\")\nif string($l) == \"xycd\" {\n\tzz += 100\n}\nzz += $c",
	"$a := [3]int{#, #, #}\n$b := $a\n$b[0] = ##\nzz += $a[0]*100 + $b[0]",
	"$a := [3]int{#, #, #}\n$l := $a[:]\n$l[0] = ##\nzz += $a[0]*100 + len($l)",
	"$a := [3]int{#, #, #}\n$p := &$a\n$p[1] = ##\n$b := *$p\n$p[1] = #\nzz += $a[1]*100 + $b[1]",
	"$a := NA{#, #, #}\nzz += $a.With(1)*100 + $a[1]\n$a.Put(1)\nzz += $a[1]",
	"$a, $b := [2]int{#, #}, [2]int{#, #}\nif $a == $b {\n\tzz += 100\n}\n$b = $a\nif $a == $b {\n\tzz += 200\n}",
	"$v, $w := R{#, #}, R{#, #}\nif $v != $w {\n\tzz += 100\n}\n$w = $v\n$w.X++\nif $v == $w {\n\tzz += 200\n}\nzz += $v.X",
	"$v := R{#, #}\n$w := $v\n$p := &$w\n$p.Set(##)\nzz += $v.X*100 + $w.X",
	"$v := R{#, #}\n$v.Set(##)\nzz += $v.M()",
	"$t := &Q{x: #}\n$c := *$t\n$c.x = ##\nzz += $t.x*100 + $c.x",
	"$t := &Q{x: #}\n$u := $t\n$u.x = ##\nzz += $t.x\nif $u == $t {\n\tzz += 1000\n}",
	"$t, $u := &Q{x: #}, &Q{x: #}\n$p := &$t.x\n$t = $u\n*$p = ##\nzz += $t.x*100 + *$p",
	"$a, $b := #, #\n$p, $q := &$a, &$b\n*$p, *$q = *$q, *$p\n$p = $q\n*$p += 10\nzz += $a*100 + $b",
	"$a := #\n$p := &$a\n*$p++\n$a *= 3\nzz += *$p*100 + $a",
	"$m := map[string]int{\"a\": #}\n$n := $m\n$n[\"a\"] = ##\n$n[\"b\"] = #\nzz += $m[\"a\"]*100 + len($m)",
	"$m := map[string][]int{\"a\": {#, #}}\n$m[\"a\"][0] = ##\n$m[\"a\"] = append($m[\"a\"], #)\nzz += $m[\"a\"][0]*10 + len($m[\"a\"]) + len($m[\"b\"])",
	"$m := map[int]*R{1: {#, #}}\n$m[1].X = ##\n$v := *$m[1]\n$m[1].X++\nzz += $m[1].X*100 + $v.X",
	"$l := []*R{{#, #}, {#, #}}\n$l[0].X = ##\nzz += $l[0].X*10 + $l[1].Y",
	"$l := [][]int{{#, #}, {#}}\n$l[1] = append($l[1], ##)\n$l[0][1] = #\nzz += $l[1][1]*10 + $l[0][1] + len($l)",
	"$v := R{#, #}\n$u := U($v)\n$u.X = ##\nzz += $v.X*100 + $u.X",

	// Nothing there yet.
	"var $m map[string]int\nif $m == nil {\n\tzz += 100\n}\nzz += len($m) + $m[\"a\"]",
	"var $l []int\nif $l == nil {\n\tzz += 100\n}\n$l = append($l, ##)\nzz += len($l)*1000 + $l[0]",
	"$l := []int{}\nif $l == nil {\n\tzz += 100\n}\n$l = nil\nif $l == nil {\n\tzz += 200\n}",
	"var $p *L\nif $p == nil {\n\tzz += 100\n}\n$p = new(L)\nif $p.next == nil && $p.x == 0 {\n\tzz += 200\n}",
	"var $v R\nvar $a [3]int\nvar $s string\nif $v == (R{}) && $a == [3]int{} && $s == \"\" {\n\tzz += 100\n}",
	"$m := map[string]int{\"a\": 0}\n_, $a := $m[\"a\"]\n$x, $b := $m[\"b\"]\nif $a && !$b {\n\tzz += 100\n}\nzz += $x",
	"$m := map[string]int{\"a\": #}\ndelete($m, \"b\")\ndelete($m, \"a\")\n_, $a := $m[\"a\"]\nif !$a {\n\tzz += 100\n}\nzz += len($m)",
	"$m := NM{}\nif $m.IsNil() {\n\tzz += 100\n}\n$m = nil\nif $m.IsNil() {\n\tzz += 200\n}",
	"$l := NL{#, #}\n$l.Put(##)\nzz += $l[0]*10 + $l.Len()",
	"$a := [...]int{2: ##, #}\n$l := []int{1: ##, 0: #, 2: 5}\nzz += len($a)*1000 + $a[2] + $l[0]*100 + $l[2]",
	"$a := []int{010: ##}\nvar $b [0x3]int\nzz += len($a)*100 + len($b)*10 + 0b11",

	// Numbers: how wide, which type, where they wrap.
	"$a := ## + 200\n$b := uint8($a)\nzz += int($b) * 10\nzz += int(int8($b))",
	"$a := uint8(200)\n$a += ##\n$a *= 3\nzz += int($a)",
	"$a := int8(100)\n$a += ##\n$a = -$a\nzz += int($a)",
	"$a := int32(1 << 30)\n$a *= #\nzz += int($a) / 1000",
	"$a := uint(#)\n$a -= 10\nif $a > 100 {\n\tzz += 100\n}\nzz += int($a>>60)",
	"$a := uint8(#)\n$b := $a - 10\nzz += int($b)\nzz += int($a) - 10",
	"$a, $b := -##, #+1\nzz += $a/$b*1000 + $a%$b",
	"$a := -##\nzz += $a>>2*10 + $a&6 + $a|1 + $a^5 + $a&^3",
	"$a := uint8(##)\nzz += int(^$a)*10 + int($a<<3) + int($a>>1)",
	"$n := #\n$a := 1 << $n\n$b := uint8(1) << $n\nzz += $a + int($b)",
	"$n := ##\n$a := uint8(3) << ($n % 9)\n$b := int64(-5) >> uint8($n)\nzz += int($a)*10 + int($b)",
	"$a := 3\n$n := 257 + #\n$a <<= uint8($n)\nzz += $a",
	"$a := 300\n$n := 257\n$a >>= uint8($n)\nzz += $a",
	"$n := uint(62 + #)\nif 1<<$n > 0 {\n\tzz += 100\n}\nif int32(1)<<$n == 0 {\n\tzz += 200\n}",
	"$a := 1\n$a = '\\uffff' * '\\uffff'\nzz += $a / 1000",
	"$a := int64('\\uffff') * 65535\nzz += int($a / 1000)",
	"$x := #\n$f := NB(true)\nif $f == ($x > 2) {\n\tzz += 100\n}\nzz += $x",
	"$x := #\nvar $f NB = $x > 2\nif $f {\n\tzz += 100\n}\nif $f == true {\n\tzz += 200\n}",
	"zz += octal([010]int{1, 2, 3})",
	"$r := 'a' + #\nzz += int($r)\nzz += int('b' - 'a')",
	"$r := 'é'\n$b := byte($r)\nzz += int($b)*10 + int($r)",
	"const $k = 'a' * 1000\nzz += int($k) / 100",
	"const $k = 1 << 40\nzz += $k >> 36",
	"const $k uint8 = 250\nzz += int($k+5) + int($k/#1)",
	"$a := NI(##)\n$b := $a + 1\nzz += int($b)*10 + int(NI(3)*$a)",
	"$a, $b := ##, ##\n$f := $a > $b\nif $f == ($b < $a) {\n\tzz += 100\n}\n$h := NB($f)\nif $h || !$h {\n\tzz += 200\n}",
	"$a := 0x7fffffffffffffff\n$a += #\nif $a < 0 {\n\tzz += 100\n}",
	"$a := uint64(1<<63 + #)\nzz += int($a>>60) + int($a%1000)",

	// Texts: bytes, letters and named strings.
	"$s := \"aé\"\nzz += len($s)*100 + int($s[1]) + len([]rune($s))*1000 + len([]byte($s))",
	"$s := \"hello\"\n$a := $s[1:3] + $s[:1] + $s[4:]\nif $a == \"elho\" {\n\tzz += 100\n}\nzz += len($a)",
	"$s := NS(\"abc\")\n$a := string($s[1:])\nif $a == \"bc\" {\n\tzz += 100\n}\nzz += int($s.First())",
	"$s := NS(\"abc\")\n$s += \"d\"\nif $s > \"abc\" {\n\tzz += 100\n}\nzz += len($s)",
	"if \"a\" < \"B\" {\n\tzz += 100\n}\nif \"ab\" < \"b\" && \"é\" > \"z\" {\n\tzz += 200\n}",
	"$b := []byte(\"abc\")\n$s := string($b)\n$b[0] = 'z'\nif $s == \"abc\" {\n\tzz += 100\n}\nzz += int($b[0])",
	"$s := string(rune(## + 20))\nzz += len($s)*100 + int($s[0])",
	"$s := string([]rune{'a', 'é', #})\nzz += len($s)",
	"$s := `a\\n`\n$a := \"a\\n\"\nzz += len($s)*10 + len($a)",
	"$s := strconv.Itoa(-##)\nzz += len($s)*100 + int($s[0])",
	"$a, $b := strconv.Atoi(\"##\")\nif $b == nil {\n\tzz += $a\n}\n_, $b = strconv.Atoi(\"x#\")\nif $b != nil {\n\tzz += 100\n}",
	"$s := strings.Repeat(\"ab\", #)\nzz += len($s)*10 + strings.Index(\"xab\", \"ab\")",
	"if strings.HasPrefix(\"abc\", \"ab\") && !strings.Contains(\"abc\", \"ac\") {\n\tzz += 100\n}",
	"$s := strings.TrimSpace(\" a \") + strings.ToUpper(\"b\")\nif $s == \"aB\" {\n\tzz += 100\n}\nzz += len($s)",
	"var $b strings.Builder\n$b.WriteString(\"ab\")\n$b.WriteByte('c')\n$b.WriteRune('é')\nzz += $b.Len()*100 + len($b.String())",
	"$e := errors.New(\"ab\")\n$f := $e\nif $e == $f && $e != nil {\n\tzz += 100\n}\nzz += len($e.Error())",

	// Methods, several results, a function that calls itself.
	"$a, $b := split(##)\nzz += $a*100 + $b",
	"zz += sum(#) + sum(#, #) * 10 + sum()",
	"$l := []int{#, #}\nzz += sum($l...)\nzz += $l[0] * 100",
	"zz += even(#) * 100",
	"$t := &Q{x: #}\n$t.Bump().Bump()\nzz += $t.cnt*10 + $t.x",
	"$v := R{#, #}\n$p := &$v\nzz += $p.M()*100 + (*$p).M()\n$p.Set(#)\nzz += $v.M()",
	"$v := early(#)\nzz += $v*100 + early(##)",

	// A pointer to something else than a struct: a list, a map, a number, an
	// element, a field; written through, moved on, kept and compared.
	"$l := []int{#, #}\n$p := &$l\n*$p = append(*$p, ##)\n(*$p)[0] = #\nzz += len($l)*1000 + $l[0]*100 + $l[2]",
	"$l := []int{#, #}\n$k := $l\n$p := &$l\n*$p = (*$p)[1:]\n(*$p)[0] = ##\nzz += $k[1]*10 + len($l)",
	"$l, $k := []int{#}, []int{#, #}\n$p := &$l\n$p, *$p = &$k, []int{##}\nzz += $l[0]*10 + len(*$p)",
	"$p := new([]int)\nif *$p == nil {\n\tzz++\n}\n*$p = append(*$p, #, ##)\n$k := *$p\n*$p = nil\nzz += $k[1]*10 + len(*$p)",
	"$l := []int{#, #}\ngrow(&$l)\ngrow(&$l)\nzz += len($l)*1000 + $l[1]*100 + $l[3]",
	"$m := map[int]int{1: #}\n$p := &$m\n(*$p)[2] = ##\n$k := $m\n*$p = map[int]int{3: #}\nzz += len($m)*1000 + $m[3]*100 + $m[2] + $k[2]",
	"var $m map[int]int\n$p := &$m\nzz += len(*$p)\n*$p = map[int]int{}\n(*$p)[1] = ##\nzz += $m[1]",
	"$s := \"ab\"\n$p := &$s\n*$p += \"c\"\n$t := *$p\n*$p = $t[2:]\nzz += len($s)*10 + len($t)",
	"$b := # > 4\n$p := &$b\n*$p = !*$p\nif $b {\n\tzz += ##\n}",
	"var $a uint8 = 250\n$p := &$a\n*$p += 1#\nzz += int($a)",
	"$a, $b := new(int), new(int)\n*$a = ##\n*$b = *$a + #\nif $a != $b {\n\tzz += *$a*100 + *$b\n}",
	"$l := []int{#, #}\n$p := &$l[0]\n$l = append($l, ##)\n*$p = ##\nzz += $l[0]*100 + *$p",
	"$l := make([]int, 2, 4)\n$p := &$l[1]\n$k := append($l, #)\n*$p = ##\nzz += $k[1]*100 + $k[2]",
	"$a := [3]int{#, #, #}\n$p := &$a[1]\n$b := $a\n*$p = ##\nzz += $a[1]*100 + $b[1]",
	"$l := []R{{#, #}, {#, #}}\n$p := &$l[1].Y\n$l[1] = R{#, ##}\nzz += *$p*100 + $l[0].Y",
	"$a := #\n$t := &J{p: &$a}\n*$t.p = ##\n$a++\nzz += *$t.p*10 + $a",
	"$l := []int{#, #}\n$t := &J{q: &$l}\n(*$t.q)[1] = ##\nzz += $l[1]\n*$t.q = []int{#}\nzz += len($l)*100 + $l[0]",
	"$a, $b := #, #\n$l := []*int{&$a, &$b}\n*$l[0] += ##\n$l[0], $l[1] = $l[1], $l[0]\n*$l[0]++\nzz += $a*100 + $b",
	"$m := map[int]*int{1: new(int)}\n*$m[1] = ##\n$p := $m[1]\ndelete($m, 1)\nzz += *$p*10 + len($m)",
	"$a, $b := #, ##\nswapP(&$a, &$b)\nzz += $a*100 + $b",
	"$l := []int{#, ##, #}\nswapP(&$l[0], &$l[1])\nzz += $l[0]*100 + $l[1]",
	"$v := R{#, ##}\nswapP(&$v.X, &$v.Y)\nzz += $v.X*100 + $v.Y",
	"$l := []int{#, #, #}\nvar $p *int\nfor $i := range $l {\n\tif $p == nil || $l[$i] > *$p {\n\t\t$p = &$l[$i]\n\t}\n}\n*$p = ##\nzz += $l[0] + $l[1]*10 + $l[2]*100",
	"var $p *int\nfor $i := 0; $i < 3; $i++ {\n\tif $i == 1 {\n\t\t$p = &$i\n\t}\n}\nzz += *$p",
	"var $p *int\nfor _, $x := range []int{#, ##, #} {\n\tif $x > 9 {\n\t\t$p = &$x\n\t}\n}\nzz += *$p",
	"$l := []int{#, #}\n$p, $q := &$l[0], &$l[:1][0]\nif $p == $q {\n\tzz += ##\n}",
	"$t := &Q{x: #}\n$p, $q := &$t.x, &$t.y\nif $p != $q {\n\tzz += ##\n}",
	"$a := #\n$p := &$a\n{\n\t$a := ##\n\t*$p += $a\n}\nzz += $a",
}

// twistDecls is what a twist may name, each written only when one does.
var twistDecls = []struct{ name, text string }{
	{"CC", "const CC = 21"},
	{"GG", "var GG = 31"},
	{"J", "type J struct {\n\tp *int\n\tq *[]int\n}"},
	{"grow", "// @ preserves t != nil && owns(*t) && ownsAll(*t)\n// @ ensures len(*t) == old(len(*t)) + 1 && (*t)[len(*t)-1] == 5\nfunc grow(t *[]int) { *t = append(*t, 5) }"},
	{"swapP", "// @ preserves a != nil && b != nil && owns(*a) && owns(*b)\n// @ ensures *a == old(*b) && *b == old(*a)\nfunc swapP(a, b *int) { *a, *b = *b, *a }"},
	{"H", "type H struct {\n\tk int\n\tl []int\n\tm NM\n\tn NI\n}"},
	{"Q", "type Q struct{ cnt, x, y int }"},
	{"L", "type L struct {\n\tx    int\n\tnext *L\n}"},
	{"R", "type R struct{ X, Y int }"},
	{"U", "type U struct{ X, Y int }"},
	{"NI", "type NI int"},
	{"NB", "type NB bool"},
	{"NS", "type NS string"},
	{"NL", "type NL []int"},
	{"NM", "type NM map[string]int"},
	{"NA", "type NA [3]int"},
	{"tick", "// @ preserves t != nil && owns(t.cnt)\n// @ ensures result == t.cnt && (old(t.cnt) < 1000 ==> t.cnt == old(t.cnt) + 1)\nfunc tick(t *Q) int {\n\tt.cnt++\n\treturn t.cnt\n}"},
	{"renew", "// @ preserves t != nil && owns(t.cnt) && owns(t.x) && owns(t.y)\n// @ ensures t.x == 4 && t.y == old(t.x) && result == 7 && (old(t.cnt) < 1000 ==> t.cnt == old(t.cnt) + 1)\nfunc renew(t *Q) int {\n\t*t = Q{cnt: t.cnt + 1, x: 4, y: t.x}\n\treturn 7\n}"},
	{"me", "// @ preserves t != nil && owns(t.cnt)\n// @ ensures result == t && (old(t.cnt) < 1000 ==> t.cnt == old(t.cnt) + 1)\nfunc me(t *Q) *Q {\n\tt.cnt++\n\treturn t\n}"},
	{"val", "// @ preserves t != nil && owns(t.cnt) && owns(t.x) && owns(t.y)\n// @ ensures t.x == old(t.x) && t.y == old(t.y) && result.X == t.x && result.Y == t.y && (old(t.cnt) < 1000 ==> t.cnt == old(t.cnt) + 1)\nfunc val(t *Q) R {\n\tt.cnt++\n\treturn R{t.x, t.y}\n}"},
	{"Get", "// @ preserves t != nil && owns(t.cnt) && owns(t.x)\n// @ ensures result.X == t.x && result.Y == t.cnt && t.cnt == old(t.cnt) && t.x == old(t.x)\nfunc (t *Q) Get() R { return R{t.x, t.cnt} }"},
	{"freshMap", "// @ preserves t != nil && owns(t.cnt)\n// @ ensures (old(t.cnt) < 1000 ==> t.cnt == old(t.cnt) + 1) && result != nil && owns(result)\nfunc freshMap(t *Q) map[int]int {\n\tt.cnt++\n\treturn map[int]int{}\n}"},
	{"freshH", "// @ preserves t != nil && owns(t.cnt)\n// @ ensures (old(t.cnt) < 1000 ==> t.cnt == old(t.cnt) + 1) && result != nil && owns(result.k) && owns(result.m) && owns(result.n)\nfunc freshH(t *Q) *H {\n\tt.cnt++\n\treturn &H{k: 3, m: NM{}}\n}"},
	{"freshList", "// @ preserves t != nil && owns(t.cnt)\n// @ ensures (old(t.cnt) < 1000 ==> t.cnt == old(t.cnt) + 1) && len(result) == 3 && ownsAll(result)\n// @ ensures result[0] == 4 && result[1] == 5 && result[2] == 6\nfunc freshList(t *Q) []int {\n\tt.cnt++\n\treturn []int{4, 5, 6}\n}"},
	{"seeGG", "func seeGG() int { return GG }"},
	{"hideGG", "// @ ensures 0 <= GG && GG < 1000 ==> result == GG + 1\nfunc hideGG(GG int) int { return GG + 1 }"},
	{"octal", "// @ ensures result == len(a)\nfunc octal(a [010]int) int { return len(a) }"},
	{"Nil", "// @ ensures result == (n == nil)\nfunc (n *NI) Nil() bool { return n == nil }"},
	{"Add", "// @ preserves t != nil && owns(t.cnt)\n// @ ensures result == t.cnt && (-1000 < old(t.cnt) && old(t.cnt) < 1000 && 0 <= n && n < 1000 ==> t.cnt == old(t.cnt) + n)\nfunc (t *Q) Add(n int) int {\n\tt.cnt += n\n\treturn t.cnt\n}"},
	{"Sum", "// @ ensures -1000 < t.cnt && t.cnt < 1000 && -1000 < t.x && t.x < 1000 ==> result == t.cnt + t.x*10\nfunc (t Q) Sum() int { return t.cnt + t.x*10 }"},
	{"Bump", "// @ preserves t != nil && owns(t.cnt) && owns(t.x)\n// @ ensures result == t && (old(t.cnt) < 1000 && old(t.x) < 1000 ==> t.cnt == old(t.cnt) + 1 && t.x == old(t.x) + 2)\nfunc (t *Q) Bump() *Q {\n\tt.cnt++\n\tt.x += 2\n\treturn t\n}"},
	{"M", "// @ ensures -1000 < r.X && r.X < 1000 && -1000 < r.Y && r.Y < 1000 ==> result == r.X*3 + r.Y\nfunc (r R) M() int { return r.X*3 + r.Y }"},
	{"Set", "// @ preserves r != nil && owns(r.X)\n// @ ensures r.X == x\nfunc (r *R) Set(x int) { r.X = x }"},
	{"First", "// @ requires len(s) > 0\n// @ ensures result == s[0]\nfunc (s NS) First() byte { return s[0] }"},
	{"Len", "// @ ensures result == len(l)\nfunc (l NL) Len() int { return len(l) }"},
	{"Put(1", "// @ preserves a != nil && owns(*a)\n// @ requires 0 <= i && i < 3\n// @ ensures a[i] == 9\nfunc (a *NA) Put(i int) { a[i] = 9 }"},
	{"Put(##", "// @ preserves ownsAll(l) && len(l) >= 1\n// @ ensures l[0] == x\nfunc (l NL) Put(x int) { l[0] = x }"},
	{"IsNil", "// @ ensures result == (m == nil)\nfunc (m *NM) IsNil() bool { return m == nil }"},
	{"With", "// @ requires 0 <= i && i < 3\nfunc (a NA) With(i int) int {\n\ta[i] = 9\n\treturn a[0] + a[1]*10 + a[2]*100\n}"},
	{"two", "// @ ensures -1000 < a && a < 1000 ==> result == a + 1 && result2 == a * 2\nfunc two(a int) (int, int) { return a + 1, a * 2 }"},
	{"pre", "// @ ensures result == b + a\nfunc pre(a, b string) string { return b + a }"},
	{"odd", "// @ ensures result == 7\nfunc odd(res0 int) int {\n\tres0++\n\treturn 7\n}"},
	{"late", "// @ ensures 0 <= a && a < 1000 && 0 <= b && b < 1000 ==> result == a - b\nfunc late(a, b int) int {\n\ta -= b\n\tb = a\n\ta = 0\n\treturn b + a\n}"},
	{"named", "// @ ensures a > 9 && a < 1000 ==> out == a + 1\n// @ ensures a <= 9 ==> out == 5\nfunc named(a int) (out int) {\n\tout = 5\n\tif a > 9 {\n\t\tout := a + 1\n\t\treturn out\n\t}\n\treturn\n}"},
	{"split", "// @ ensures result == n / 10 && result2 == n % 10\nfunc split(n int) (int, int) {\n\ta, b := n/10, n%10\n\treturn a, b\n}"},
	{"sum", "// @ preserves readsAll(xs)\nfunc sum(xs ...int) int {\n\tt := 0\n\t// @ invariant readsAll(xs)\n\tfor _, x := range xs {\n\t\tt += x\n\t}\n\treturn t\n}"},
	{"even", "// @ requires n >= 0\n// @ decreases n\n// @ ensures result == (n + 1) % 2\nfunc even(n int) int {\n\tif n == 0 {\n\t\treturn 1\n\t}\n\treturn 1 - even(n-1)\n}"},
	{"early", "// @ ensures a > 9 ==> result == 1\n// @ ensures 0 <= a && a <= 9 ==> result == a * 2\nfunc early(a int) int {\n\tfor i := 0; i < 3; i++ {\n\t\tif a > 9 {\n\t\t\treturn i + 1\n\t\t}\n\t\tbreak\n\t}\n\treturn a * 2\n}"},
}

var (
	newName   = regexp.MustCompile(`\$[a-z]\b`)
	twistWord = regexp.MustCompile(`##|#`)
)

// twist writes one of them, and notes what it names for twistDecl.
func (g *rgen) twist(i int) {
	t := twists[i]
	var need func(text string)
	need = func(text string) {
		for _, d := range twistDecls {
			if names(text, d.name) && !g.twisted[d.name] {
				g.twisted[d.name] = true
				need(d.text)
			}
		}
	}
	need(t)
	fresh := map[string]string{}
	t = newName.ReplaceAllStringFunc(t, func(n string) string {
		if fresh[n] == "" {
			fresh[n] = g.next("z" + n[1:])
		}
		return fresh[n]
	})
	t = twistWord.ReplaceAllStringFunc(t, func(n string) string {
		if n == "##" {
			return fmt.Sprint(10 + g.r.Intn(90))
		}
		return fmt.Sprint(g.r.Intn(10))
	})
	for l := range strings.Lines(g.own(t)) {
		g.line("%s", strings.TrimRight(l, "\n"))
	}
}

// twistDecl writes the declarations that the twists named.
func (g *rgen) twistDecl() {
	for _, d := range twistDecls {
		if g.twisted[d.name] {
			g.out.WriteString("\n" + g.own(d.text) + "\n")
		}
	}
}

// own gives the declarations names of this program: many share a package.
func (g *rgen) own(text string) string {
	if g.realm { // where only what is not kept may be written
		text = strings.ReplaceAll(text, "preserves t != nil && ", "preserves t != nil && owned(t) && ")
		text = strings.ReplaceAll(text, "preserves r != nil && ", "preserves r != nil && owned(r) && ")
	}
	for _, d := range twistDecls {
		if !strings.Contains(d.name, "(") && !strings.Contains(d.text, ") "+d.name+"(") { // a method's name may stay
			text = replaceWord(text, d.name, d.name+fmt.Sprint(g.id))
		}
	}
	return text
}

// names reports that text uses a declaration's name.
func names(text, name string) bool {
	if strings.Contains(name, "(") {
		return strings.Contains(text, name)
	}
	return regexp.MustCompile(`\b` + name + `\b`).MatchString(text)
}

// twistProgram is every twist by itself: id counts through them, in each of
// the places that code can stand in.
const twistPlaces = 5

func twistProgram(seed int64, id int) string {
	g := &rgen{r: rand.New(rand.NewSource(seed*1_000_003 + int64(id))), id: id, twisted: map[string]bool{}}
	i, place := id%len(twists), id/len(twists)%twistPlaces
	head, before, after := "P%d() int {", "", ""
	switch place {
	case 1:
		before, after = "if zz == 0 {", "}"
	case 2:
		before, after = "for i := 0; i < 2; i++ {", "}"
	case 3:
		before, after = "switch {\ncase zz == 1:\n\tzz = 50\ndefault:", "}"
	case 4:
		head = "h%d(zz int) int {"
	}
	g.line("func "+head, id)
	g.depth = 1
	if place != 4 {
		g.line("zz := 0")
	}
	if before != "" {
		g.line("%s", before)
		g.depth++
	}
	g.twist(i)
	if after != "" {
		g.depth--
		g.line("%s", after)
	}
	g.line("return zz")
	g.depth = 0
	g.line("}")
	if place == 4 {
		g.line("\nfunc P%d() int {", id)
		g.line("\ta := h%d(0)", id)
		g.line("\treturn h%d(a) + a", id)
		g.line("}")
	}
	g.twistDecl()
	return g.out.String()
}
