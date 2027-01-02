package main

import (
	"fmt"
	"math/rand"
	"regexp"
	"slices"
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
	"var $r rune = 'a' + #\nzz += int($r)\nzz += int('b' - 'a')",
	"$r := 'é'\n$b := byte($r)\nzz += int($b)*10 + int($r)",
	"const $k = 'a' * 1000\nzz += int($k) / 100",
	"$n := uint(#)\nvar $b int8 = 1 << $n\nif int8(1)<<$n == $b {\n\tzz += 100\n}\nzz += int($b)",
	"$l := []int{5, 6, 7, 8}\n$n := # % 2\nzz += $l[1<<$n]",
	"$n := #\nvar $a int64 = 3\n$a += 1 << $n\nzz += int($a | 1<<$n)",
	"$n := #\n$a := uint8(200)\n$b := $a + 1<<$n\nzz += int($b)",
	"$n := #\n$m := map[int]int{1 << $n: 4}\nzz += $m[1<<$n]",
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
	"$l, $k := []int{#}, []int{#, #}\n$p := &$l\n$p, *$p = &$k, []int{##}\nzz += $l[0]*10 + len(*$p)",
	"$p := new([]int)\nif *$p == nil {\n\tzz++\n}\n*$p = append(*$p, #, ##)\n$k := *$p\n*$p = nil\nzz += $k[1]*10 + len(*$p)",
	"$l := []int{#, #}\ngrow(&$l)\ngrow(&$l)\nzz += len($l)*1000 + $l[1]*100 + $l[3]",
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

	// An address and an error: told apart, handed on, kept, given back.
	"$a := address(\"g1a\")\n$b := adr($a, # > 4)\nif $a == $b {\n\tzz += 100\n}\nif $b != address(\"g1zz\") {\n\tzz += 200\n}\nzz += len(string($b))",
	"$a := address(\"g1a\")\n$s := $a.String() + \"b\"\n$a = address($s)\nif $a == \"g1ab\" {\n\tzz += 100\n}\nzz += len($s)",
	"$a, $b := address(\"g1a\"), address(\"\")\n$b, $a = $a, $b\nif $a == \"\" && $b != \"\" {\n\tzz += 100\n}\nif $a.IsValid() {\n\tzz += 200\n}",
	"const $k = address(\"g1k\")\nvar $a address\nif $a == $k {\n\tzz += 100\n}\n$a = address($k)\nif $a == $k {\n\tzz += 200\n}",
	"$o := &OW{who: \"g1a\"}\nif $o.is(\"g1a\") && !$o.is(\"g1b\") {\n\tzz += 100\n}\n$o.give(\"g1b\")\nif $o.is(\"g1b\") && $o.was == \"g1a\" {\n\tzz += 200\n}",
	"$l := []address{\"g1a\", \"g1b\"}\nvar $a address\nfor _, $x := range $l {\n\tif $x != \"g1a\" {\n\t\t$a = $x\n\t}\n}\nif $a == $l[1] {\n\tzz += 100\n}\nzz += len($l)",
	"$m := map[address]int{\"g1a\": #}\n$m[\"g1a\"] += ##\n$m[address(\"g1\" + \"b\")]++\n_, $b := $m[\"g1c\"]\nif !$b {\n\tzz += 100\n}\nzz += $m[\"g1a\"] + len($m)*1000",
	"$e := chk(#)\nif $e != nil {\n\tzz += 100\n}\nif $e == errA {\n\tzz += 200\n}\nif $e == errB {\n\tzz += 400\n}",
	"var $e error\nif $e == nil {\n\tzz += 100\n}\n$e = errA\n$f := $e\nif $f == errA && $f != errB {\n\tzz += 200\n}\nzz += len($f.Error())",
	"$e, $f := errors.New(\"a\"), errors.New(\"a\")\nif $e == $f {\n\tzz += 100\n}\nif $e.Error() == $f.Error() {\n\tzz += 200\n}",
	"$a, $e := half(#)\nif $e != nil {\n\tzz += 100 + len($e.Error())\n} else {\n\tzz += $a\n}\n$a, $f := half($a * 2)\nif $f == nil {\n\tzz += $a * 1000\n}",
	"$w := &WE{}\n$w.n, $w.err = half(7)\nif $w.err == errA {\n\tzz += 100\n}\n$w.err = nil\nif $w.last() == nil {\n\tzz += 200\n}\nzz += $w.n",
	"if $e := chk(9); $e != nil {\n\tzz += 100\n} else if $e == nil {\n\tzz += 200\n}\nif zz < 0 {\n\tpanic(errA)\n}",
	"$e := quarter(##)\nif $e == errA {\n\tzz += 100\n} else if $e == nil {\n\tzz += 200\n}",

	// Lists of texts, of bytes and of lists.
	"$l := wordsOf(\"a\", \"bc\", \"#\")\n$l = append($l, \"d\", \"e\")\n$l[0] = $l[1] + $l[2]\nfor $i, $x := range $l {\n\tzz += len($x) * ($i + 1)\n}",
	"$l := wordsOf()\nif $l == nil {\n\tzz += 100\n}\n$l = wordsOf([]string{\"a\", \"b\"}...)\nzz += len($l)",
	"var $l []string\nfor _, $x := range wordsOf(\"ab\", \"\", \"c\") {\n\tif $x == \"\" {\n\t\tcontinue\n\t}\n\t$l = append($l, $x+\"z\")\n}\nif $l[0] == \"abz\" {\n\tzz += 100\n}\nzz += len($l)",
	"$l := make([]string, 2)\nif $l[0] == \"\" {\n\tzz += 100\n}\n$l[1] = \"ab\"\n$k := make([]string, 0, 3)\n$k = append($k, $l[1:]...)\nzz += len($k)*10 + cap($k)",
	"$w := &WL{tags: []string{\"a\", \"b\"}}\n$l := $w.all()\n$l[0] = \"abc\"\nzz += len($w.tags[0])*100 + len($l)",
	"$l := [][]string{{\"a\", \"b\"}, {}}\n$l = append($l, []string{\"c\"})\n$l[1] = append($l[1], \"d\", \"e\")\nfor _, $x := range $l {\n\tzz = zz*10 + len($x)\n}\nzz += len($l[2][0])",
	"$b := rawOf(\"abc\", 5)\n$b[1] = $b[0]\n$c := $b[1:3]\n$c[1]++\nzz += int($b[2])*10 + len($c) + cap($b)*1000",
	"$b := make([]byte, 0, 4)\n$b = append($b, 'a', #)\n$b = append($b, \"xy\"...)\n$c := append($b, 1)\n$b[0] = ##\nzz += int($c[0])*10 + len($c)*1000 + int($b[3])",
	"$a := arr4(##)\n$c := $a[1:3]\n$c[1] = #\nzz += int($a[0]) + int($a[1])*10 + int($a[2])*1000",
	"var $a [4]byte\ncopy($a[:], \"xyz\")\ncopy($a[1:], $a[:2])\nzz += int($a[0]) + int($a[1])*10 + int($a[2])*100 + int($a[3])*1000",
	"$a := arr4(#)\nif $a == arr4(5) {\n\tzz += 100\n}\n$b := $a\n$b[3] = 1\nif $a != $b {\n\tzz += 200\n}\nzz += len($a) + cap($a[:2])",
	"$l := strings.Split(\"a,bc,\", \",\")\n$s := strings.Join($l, \"-\")\nzz += len($l)*100 + len($s)\nif $s == \"a-bc-\" {\n\tzz += 1000\n}",
	"$s := strings.TrimPrefix(\"abab\", \"ab\") + strings.ToLower(\"AB\")\n$t := strings.ReplaceAll($s, \"ab\", \"c\")\nzz += len($s)*10 + len($t)",
	"$s := strconv.FormatInt(-##, 10) + strconv.FormatBool(# > 4) + strconv.FormatUint(#, 2)\nzz += len($s)",
	"$a, $b := strconv.ParseUint(\"##\", 10, 64)\nif $b == nil {\n\tzz += int($a)\n}",
	"$s := \"k=v=w\"\n$i := strings.IndexByte($s, '=')\nif $i >= 0 {\n\t$k, $v := $s[:$i], $s[$i+1:]\n\tzz += len($k)*10 + len($v)\n}",
	"var $b strings.Builder\nbld(&$b, \"ab\")\nbld(&$b, \"c\")\n$s := $b.String()\nbld(&$b, \"de\")\nzz += len($s)*10 + $b.Len()",
	"$p := &strings.Builder{}\n$p.WriteString(\"ab\")\n$s := $p.String()\n$p.WriteString($s + $s)\nzz += len($p.String())*10 + len($s)",
	"$s := \"ab\"\n$c := $s[0]\n$c -= 32\nfor _, $x := range $s {\n\tif $x == 'b' {\n\t\tzz += 100\n\t}\n}\nzz += int($c)",
	"if \"ab\" > \"aa\" {\n\tzz += 100\n}\n$s := \"x#\"\nif $s <= \"x5\" {\n\tzz += 200\n}\nif $s >= \"x\" && \"é\" > $s {\n\tzz += 400\n}",
	"const $k = \"ab\" + \"c\"\n$s := $k + \"d\" + \"e\"\nif $s == \"abcde\" {\n\tzz += 100\n}\nzz += len($k) + int($k[1])",

	// Several results, named ones, and a call that gives all of another's.
	"$a, $b := passOn(#)\nzz += $a*100 + $b\n$b, _ = passOn($a)\nzz += $b",
	"$v, $b := look(map[string]int{\"a\": ##}, \"a\")\nif $b {\n\tzz += $v\n}\n$v, $b = look(nil, \"a\")\nif !$b {\n\tzz += 100 + $v\n}",
	"$s, $b := firstWord(\"ab cd\")\nif $b {\n\tzz += len($s) * 100\n}\n$t, $c := firstWord(\"\")\nif !$c && $t == \"none\" {\n\tzz += 1000\n}",
	"$v, $w := flip(R{#, ##}), R{#, #}\n$w = flip($w)\nzz += $v.X*100 + $w.Y + flip(flip($v)).X*10000",
	"$v := R{#, ##}\n$w, $b := flipIf($v, $v.Y > 50)\nif $b {\n\tzz += 10000\n}\nzz += $w.X*100 + $v.X",
	"$a := [2]int{#, #}\n$s := 0\n$a[1], $s = two($a[0])\nzz += $a[1]*100 + $s*10 + $a[0]",
	"$x, $y := two(#)\n$y, $z := two($x)\nzz += $x*10000 + $y*100 + $z",
	"$m := map[string]bool{}\nvar $b bool\n$m[\"a\"], $b = true, $m[\"a\"]\n$c, $d := $m[\"a\"]\nif $c && $d && !$b {\n\tzz += 100\n}",
	"$a, $b, $c := three(#)\nzz += $a*100 + $b*10 + $c\n$a, _, $c = three($b)\nzz += $a*1000 + $c",
	"zz += spread(two(#))\nzz += spread(passOn(#)) * 100",

	// Loops and switches written in the rarer ways.
	"$i := 0\nfor {\n\t$i++\n\tif $i%2 == 0 {\n\t\tcontinue\n\t}\n\tif $i > 6 {\n\t\tbreak\n\t}\n\tzz += $i * 10\n}\nzz += $i",
	"$i := 0\nfor ; $i < 4; $i += 2 {\n\tif $i == 2 {\n\t\tcontinue\n\t}\n\tzz += 10\n}\nzz += $i",
	"for $i := 0; $i < 5; {\n\t$i += 2\n\tif $i == 2 {\n\t\tcontinue\n\t}\n\tzz += $i * 10\n}",
	"for $i := 5; ; $i-- {\n\tif $i < 3 {\n\t\tbreak\n\t}\n\tzz += $i * 10\n}",
	"for range []int{1, 2, 3} {\n\tzz += 10\n}\nfor $i := range \"aéb\" {\n\tzz += $i\n}",
	"$a := uint8(#)\nswitch $a {\ncase 0, 1, 2, 3:\ncase 4, 5:\n\tzz += 100\ndefault:\n\tzz += 200\n}",
	"switch {\n}\nswitch $a := ##; $a {\ndefault:\n}\nswitch {\ndefault:\n\tzz += 100\n}",
	"$s := \"b#\"\nswitch $s[:1] {\ncase \"a\":\n\tzz += 100\ncase \"b\", \"c\":\n\tif $s[1] > '4' {\n\t\tbreak\n\t}\n\tzz += 200\n}\nzz += len($s)",
	"$a := address(\"g1b\")\nswitch $a {\ncase \"g1a\":\n\tzz += 100\ncase \"g1b\":\n\tzz += 200\n}",
	"for $i := 0; $i < 3; $i++ {\n\tfor $j := 0; ; $j++ {\n\t\tif $j > $i {\n\t\t\tbreak\n\t\t}\n\t\tif $j == 1 {\n\t\t\tcontinue\n\t\t}\n\t\tzz += $i*10 + $j\n\t}\n}",
	"if $a := #; $a > 3 {\n\t;\n} else {\n\tzz += 100\n}\nif zz == 100 {\n} else if zz == 0 {\n\tzz += 200\n}",

	// Named types and their constants.
	"$a := NU(#)\nif $a >= NC {\n\tzz += 100\n}\n$b := NA2 | NB2\nif $b&NB2 != 0 && $b&NC == 0 {\n\tzz += 200\n}\nzz += int($a) + int(NC)*10",
	"$a := NB2\nswitch $a {\ncase NA2:\n\tzz += 100\ncase NB2, NC:\n\tzz += 200\n}\nif $a.name() == \"two\" {\n\tzz += 1000\n}\nzz += len(NU(9).name())",
	"$a := uint64(##)\n$b := NU($a)\n$a = uint64($b) * 3\n$b++\nzz += int($a) + int($b)*1000",
	"$w := &WN{id: NB2, ks: []NU{NC, NA2}}\n$w.id |= $w.ks[0]\nzz += len($w.id.name())*100 + int($w.id)\nfor _, $x := range $w.ks {\n\tzz += int($x) * 1000\n}",
	"$a := NU(#)\n$p := &$a\n$p.up()\n$p.up()\n$a.up()\nzz += int($a)*10 + int(*$p)",
	"$n := NS(\"ab\")\n$s := string($n) + \"c\"\n$n = NS($s)\nif $n == \"abc\" {\n\tzz += 100\n}\nzz += len($n[1:])",
	"$m := NM{\"a\": #}\n$m.inc(\"a\")\n$m.inc(\"b\")\nzz += $m[\"a\"]*10 + $m[\"b\"] + len($m)*1000",
	"$r := RW(\"abc\")\n$r.first('z')\nzz += int($r[0]) + $r.size()*1000\n$r.cut()\nzz += len($r)",
	"const $a uint8 = 1 << 3\nconst $b int8 = -5\nvar $c = $a + 240\nzz += int($c) + int($b)*2 + int($b>>1)",
	"$a := uint64(0xff)\n$n := uint64(#)\n$b := $a<<$n | $a>>$n\n$b >>= 2\n$b <<= uint8(3)\nzz += int($b % 1000)",
	"if math.MaxInt64 > math.MaxInt32 {\n\tzz += 100\n}\n$a := math.MaxInt8 + #\nzz += $a\n$b := int64(math.MinInt64)\n$b--\nif $b == math.MaxInt64 {\n\tzz += 1000\n}",
	"zz += int(ticks) + len(LBL) + int(LBL[0])\n$a := ticks * 3\nif $a > 60 {\n\tzz += 1000\n}",

	// Objects in lists, out of loops, out of each other and two at once.
	"$l, $k := []R{{#, #}}, []R{{#, #}, {#, ##}}\n$l = append($l, $k...)\n$k[1].X = ##\nzz += $l[2].X*100 + len($l)*10 + $k[1].X*10000",
	"$l := []R{{#, #}, {#, #}}\nfor $i, $x := range $l {\n\t$x.X = ##\n\t$l[$i].Y += $x.X\n}\nzz += $l[0].X*100 + $l[1].Y",
	"$p, $q := pairOf(#)\n$p.X = ##\nif $p != $q {\n\tzz += 10000\n}\nzz += $p.X*100 + $q.X",
	"zz += R{#, #}.M()*100 + flip(R{#, #}).M()\n(&R{1, 2}).Set(3)",
	"$l := []*Q{{x: #}, {x: #}}\nfor _, $x := range $l {\n\t$x.Add(3)\n\t$x.Bump()\n}\nzz += $l[0].cnt*100 + $l[1].x",
	"$a := #\n$p, $b := atLeast(&$a, 5)\n*$p = ##\nif $b {\n\tzz += 10000\n}\nzz += $a*100 + *$p",
	"$l := []string{\"a\", \"b\"}\n$p := &$l\n*$p = append(*$p, \"cd\")\n(*$p)[0] = \"xyz\"\nfor _, $x := range *$p {\n\tzz = zz*10 + len($x)\n}",

	// Plain forms that real packages use most, and no shape above has.
	"$l := strings.SplitN(\"a,bc,d\", \",\", 2)\nzz += len($l) * 100\nif len($l) == 2 && $l[0] == \"a\" && $l[1] == \"bc,d\" {\n\tzz += 1000\n}",
	"$a, $b, $c := strings.Cut(\"key=va=l\", \"=\")\nif $c {\n\tzz += len($a)*10 + len($b)\n}\n$a, $b, $c = strings.Cut($a, \"=\")\nif !$c && $b == \"\" {\n\tzz += len($a) * 1000\n}",
	"$a := strings.Trim(\"--a-b-\", \"-\")\n$b := strings.Replace(\"aaaa\", \"aa\", \"b\", #)\nzz += len($a)*100 + len($b)\nif $a == \"a-b\" {\n\tzz += 1000\n}",
	"$a := strconv.Quote(\"a\\\"b\")\nzz += len($a)*10 + len(html.EscapeString(\"<#>\"))",
	"$a, $c := bits.Add64(1<<63, 1<<63+#, 1)\n$d, $b := bits.Sub64(#, ##, 0)\nzz += int($a) + int($c)*100 + int($b)*1000 + int($d%7)",
	"$h, $l := bits.Mul64(1<<40, 1<<30)\n$q, $r := bits.Div64(#, ##, 10)\nzz += int($h) + int($l%1000) + int($q%1000) + int($r) + bits.Len64(uint64(##))*1000",
	"$a := markdown.StripBidiAndZeroWidth(\"a\\u200bb#\")\n$b := markdown.NormalizeBreaks(\"a\\r\\nb\")\nzz += len($a)*100 + len($b)",
	"$l := strings.Fields(\"  ab  c \")\nzz += len($l) * 100\nfor _, $x := range $l {\n\tzz += len($x)\n}",
	"$a := strings.LastIndex(\"abcabc\", \"b\")*10 + strings.Count(\"abcabc\", \"bc\")\nif strings.HasSuffix(\"abc\", \"bc\") && strings.EqualFold(\"aB\", \"Ab\") {\n\t$a += 100\n}\nzz += $a",
	"if isOdd(#) {\n\tzz += 100\n}\n$b := isOdd(##) || isOdd(#)\nif !$b == isOdd(4) {\n\tzz += 1000\n}",
	"$l := words2(#)\nfor _, $x := range $l {\n\tzz = zz*3 + len($x)\n}\nzz += count2($l)",
	"$l := []string{\"x\", \"yy\", \"zzz\"}\nzz += count2($l)*100 + count2($l[1:])*10 + count2(nil)\n$k := $l[1:2]\nzz += len($k[0]) * 1000",
	"if $e := keep2(errA); $e == errA {\n\tzz += 100\n}\nif keep2(nil) == nil && keep2(chk(3)) == nil {\n\tzz += #\n}",
	"$a, $e := who2(#)\nif $e != nil {\n\tzz += 1000\n}\nzz += len(string($a))\n$a, $e = who2(##)\nif $a == \"\" && $e != nil {\n\tzz += 10000\n}",
	"$l := []address{\"g1a\", \"g1bb\"}\nzz += any2(\"g1bb\", $l...)*100 + any2(\"g1a\") + any2(\"g1c\", \"g1a\", \"g1c\")*10",
	"$l := []address{\"g1a\"}\n$l = append($l, \"g1bb\", address(\"g1#\"))\n$l = drop2($l, 0)\nfor $i, $x := range $l {\n\tzz += len($x.String()) * ($i + 1)\n}",
	"$a := wide(#)\n$b := uint8($a) + uint8(250)\nzz += int($b) + int(wide(300)%7)",
	"$l := make([]uint64, 2)\n$l[0], $l[1] = uint64(#), uint64(##)\n$l[1] = $l[0]\n$l = raise2($l, 3)\nzz += int($l[0])*100 + int($l[1]) + len($l)*1000",
	"$l := make([]uint64, 0, 2)\n$l = append($l, uint64(##))\n$k := raise2($l[:1], uint64(#))\nzz += int($k[0]) + cap($l)*1000",
	"$a, $b := halves(uint64(##))\nzz += int($a)*100 + int($b)\n$a, _ = halves(1)\nzz += int($a) * 10000",
	"$a := negate(int64(#))\n$a -= -3\nif $a <= 0 {\n\tzz += 100\n}\nzz += int($a % 5)",
	"$k := span(#) + 2*span(1)\nif $k < hour && $k != 0 {\n\tzz += 100\n}\n$k *= 60\nzz += int($k / minute)",
	"$k := minute\nfor $i := 0; $i < 3; $i++ {\n\t$k += minute * 2\n}\nif $k >= hour {\n\tzz += 100\n}\nzz += int($k)",
	"$w := &G2{rows: [][]string{{\"a\"}, {\"b\", \"cc\"}}}\nfor _, $r := range $w.rows[1:] {\n\tfor $i := range $r {\n\t\tzz += len($r[$i]) * ($i + 1)\n\t}\n}\n$w.rows = $w.rows[:1]\nzz += len($w.rows) * 100",
	"$m := make(map[string]bool)\n$m[\"a\"] = true\nif !$m[\"b\"] {\n\tzz += 100\n}\n$m[\"b\"] = !$m[\"a\"]\nzz += len($m)\n$k := marks2(\"x\", \"y\", \"x\")\nif $k[\"x\"] && !$k[\"z\"] {\n\tzz += len($k) * 1000\n}",
	"$k := ID2(#)\n$k = ID2(uint64($k) + 1)\nif $k.ok() {\n\tzz += 100\n}\n$m := map[ID2]int{$k: ##}\nzz += $m[$k] + len($k.hex())",
	"var $k ID2\nif !$k.ok() {\n\tzz += 100\n}\n$t := &T2{id: 5, n: []uint64{1, 2, 0, 0}}\n$k = $t.id\n$t.id++\n$t.n[3] = $t.n[1]\n$t.n[0], $t.n[1] = $t.n[1], $t.n[0]\nzz += int($k)*10 + int($t.id) + int($t.n[3])*1000 + int($t.n[0])*10000",
	"$t := &T2{who: \"g1a\"}\n$a := $t.who\n$t.who = address(\"g1zz\")\nif $a != $t.owner2() {\n\tzz += 100\n}\nzz += len(string($t.owner2()))",
	"$l := rows2(#)\n$l[0].X = ##\nzz += $l[0].X*10 + $l[1].X + len($l)*1000\n$k := total2($l)\nzz += $k",
	"$l := make([]R, 2)\n$l[1] = R{#, #}\n$l[0] = $l[1]\n$l[1].X = ##\nzz += total2($l)*10 + $l[0].X",
	"if $l, $b := rows3(#); $b {\n\tzz += total2($l)\n} else if $l == nil {\n\tzz += 1000\n}",
	"$s := \"hello\"\n$i := #\nif $i < len($s) {\n\t$s = $s[$i:]\n}\n$s = $s[:1]\nzz += len($s + \"ab\"[1:]) + int($s[0])",
	"$s := label2(\"x\"+strconv.Itoa(#), \"\")\n$s = label2($s, label2(\"\", $s))\nzz += len($s)",
	"println(\"a\", #, true)\nprintln(\"done\")\nprint(\"x\\n\")\nzz += #",
	"$a, $b, $c, $d := four(#)\nzz += $a + $b*10\nif $c {\n\tzz += len($d) * 100\n}",
	"$a := #\n$b := uint8($a)\nif min2($b, 4) == $b {\n\tzz += 100\n}\n$b = min2(200, $b+100)\nzz += int($b)",
	"$k := KA\nswitch $k {\ncase KB, KC:\n\tzz += 100\ncase KA:\n\tzz += 200\n}\n$l := []K2{KB, KC}\nfor $i, $x := range $l {\n\tif $x == KC {\n\t\tzz += $i * 10\n\t}\n\tzz += len(string($x))\n}\nzz += len(kinds2($l...)) * 1000",
	"$k := K2(\"c#\")\nif $k.known() || KB.known() {\n\tzz += 100\n}\n$s := string($k) + string(KA)\nzz += len($s)",
	"$l := []bool{true, false, #%2 == 0}\nzz += yes2($l)*100\n$l[1] = !$l[1]\nzz += yes2($l)",
	"$l := [][]uint64{{1}, nil, {#, ##}}\n$a := uint64(0)\nfor _, $r := range $l {\n\tfor _, $x := range $r {\n\t\t$a += $x\n\t}\n\t$a *= 2\n}\nzz += int($a) + len($l)*10000",
	"$e := check3(#, \"a\")\nif $e == nil {\n\tzz += 100\n} else if $e.Error() == \"aa\" {\n\tzz += 200\n}\nif check3(1, \"\") != nil {\n\tzz += 1000\n}",
	"$a := []int64{-#, ##, 3}\n$l, $n := int64(0), 0\nfor $i := len($a) - 1; $i >= 0; $i-- {\n\t$l = -$l + $a[$i]\n\t$n++\n}\nzz += int($l) + $n*100\n$a = $a[1:2]\nzz += int($a[0]) * 1000",
	"$m := map[string]string{\"a\": \"xy\"}\n$m[\"b\"] = $m[\"a\"] + $m[\"c\"]\n$a, $b := $m[\"b\"]\nif $b {\n\tzz += len($a) * 100\n}\nif $m[\"q\"] == \"\" {\n\tzz += len($m)\n}",
	"$a := table2[#%4] + table2[3]\nzz += int($a)\nfor _, $x := range names2 {\n\tzz += len($x) * 100\n}",
	"$a := start2\nif $a == \"g1start\" {\n\tzz += 100\n}\nzz += len(string($a)) + len(hello2) + int(size2)",
	"$w := &G2{rows: [][]string{{\"a\"}, {\"b\", \"cc\"}}}\n$w.grow2(\"zz\")\nzz += len($w.rows) * 100",
	"if evens3(#, ##) {\n\tzz += 100\n}\nif !evens3(2, 4) || evens3(1, 1) {\n\tzz += 1000\n}",
	"$l := pick3(#)\n$l = append($l, \"q\")\nfor _, $x := range $l {\n\tzz = zz*2 + len($x)\n}",
	"$t := &S3{n: #, err: errA}\nif $t.why() == errA {\n\tzz += 100\n}\n$t.err = nil\nif $t.why() == nil {\n\tzz += $t.n\n}\nvar $e error\n$e = chk(##)\nif $e != nil {\n\t$t.err = $e\n}\nif $t.err == errA {\n\tzz += 1000\n}",
	"$a := sign3(int64(-#)) + sign3(5)*10 + sign3(0)*100\nzz += int($a)",
	"$a := level3(uint32(##))\nif $a > 7 {\n\t$a = 7\n}\nzz += int($a) + int(level3(3))*100",
	"$b, $c := seen3(\"ab\", #)\nif $b {\n\tzz += 100\n}\nif !$c {\n\tzz += 1000\n}",
	"$l, $n := most3([]R{{#, 1}, {##, 2}, {#, 3}})\n$l[0].Y = 9\nzz += $l[0].Y*100 + len($l)*10 + $n",
	"$l, $b := parts3(\"a:b:c\")\nif $b {\n\tzz += len($l)*100 + len($l[0])\n}\n_, $b = parts3(\"abc\")\nif !$b {\n\tzz += 1000\n}",
	"$a := adr(\"g1a\", # > 4)\n$a = adr(adr($a, true), even3(adr(\"g1b\", false)))\nzz += len(string($a))",
	"$t := &S3{n: #, ok: true}\nif evens3($t.n, $t.n) == flag3($t.ok, !$t.ok) {\n\tzz += 100\n}\n$t.ok = flag3(!$t.ok, $t.ok)\nif $t.ok {\n\tzz += 1000\n}",
	"$s := \"abcdef\"\nzz += size3($s[1:], $s[:#%3]) + size3($s[2:4]+\"x\", \"\")*100",
	"$l := kinds3()\nfor $i, $k := range $l {\n\tif $k == KB {\n\t\tzz += ($i + 1) * 100\n\t}\n}\nzz += len($l)",
	"$a := minute * 5\nif $a == 300 && $a < hour && $a > minute {\n\tzz += 100\n}\n$b := minute * span(#)\nzz += int($b) + int(hour-$a)*1000",
	"$l, $a := later3(#)\nzz += len($l)*100 + int($a)",
	"$t := &S3{}\n$t.by = mk3().by\n$t.by = address(\"g1\" + strconv.Itoa(#))\n$a := $t.by\n$t.by = \"\"\nif $a != $t.by {\n\tzz += len(string($a))\n}",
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
	{"adr", "// @ ensures b ==> result == a\n// @ ensures !b ==> result == \"g1zz\"\nfunc adr(a address, b bool) address {\n\tif b {\n\t\treturn a\n\t}\n\treturn \"g1zz\"\n}"},
	{"OW", "type OW struct {\n\twho, was address\n}\n\n// @ preserves o != nil && owns(o.who)\n// @ ensures result == (o.who == a) && o.who == old(o.who)\nfunc (o *OW) is(a address) bool { return o.who == a }\n\n// @ preserves o != nil && owns(o.who) && owns(o.was)\n// @ ensures o.who == a && o.was == old(o.who)\nfunc (o *OW) give(a address) { o.was, o.who = o.who, a }"},
	{"errA", "var errA = errors.New(\"aa\")"},
	{"errB", "var errB = errors.New(\"aa\")"},
	{"chk", "// @ ensures (result == nil) == (a <= 5)\nfunc chk(a int) error {\n\tif a > 5 {\n\t\treturn errA\n\t}\n\treturn nil\n}"},
	{"half", "// @ ensures a % 2 == 0 ==> result == a / 2 && result2 == nil\n// @ ensures a % 2 != 0 ==> result == 0 && result2 != nil\nfunc half(a int) (int, error) {\n\tif a%2 != 0 {\n\t\treturn 0, errA\n\t}\n\treturn a / 2, nil\n}"},
	{"quarter", "func quarter(a int) (err error) {\n\ta, err = half(a)\n\tif err != nil {\n\t\treturn err\n\t}\n\t_, err = half(a)\n\treturn\n}"},
	{"WE", "type WE struct {\n\tn   int\n\terr error\n}\n\n// @ preserves w != nil && owns(w.err)\n// @ ensures result == w.err && w.err == old(w.err)\nfunc (w *WE) last() error { return w.err }"},
	{"wordsOf", "// @ preserves readsAll(s)\n// @ ensures ownsAll(result) && len(result) == len(s)\nfunc wordsOf(s ...string) []string {\n\tout := []string{}\n\t// @ invariant readsAll(s) && ownsAll(out) && 0 <= i && i <= len(s) && len(out) == i\n\tfor i := 0; i < len(s); i++ {\n\t\tout = append(out, s[i])\n\t}\n\treturn out\n}"},
	{"WL", "type WL struct{ tags []string }\n\n// @ preserves w != nil && owns(w.tags) && readsAll(w.tags)\n// @ ensures ownsAll(result) && len(result) == len(w.tags)\nfunc (w *WL) all() []string {\n\tout := make([]string, len(w.tags))\n\tcopy(out, w.tags)\n\treturn out\n}"},
	{"rawOf", "// @ requires n >= len(s)\n// @ ensures ownsAll(result) && len(result) == len(s)\nfunc rawOf(s string, n int) []byte {\n\tb := make([]byte, 0, n)\n\treturn append(b, s...)\n}"},
	{"arr4", "// @ ensures result[1] == n && result[0] == 0\nfunc arr4(n byte) [4]byte {\n\tvar a [4]byte\n\ta[1] = n\n\treturn a\n}"},
	{"bld", "// @ preserves b != nil\nfunc bld(b *strings.Builder, s string) { b.WriteString(s) }"},
	{"passOn", "// @ ensures -1000 < a && a < 1000 ==> result == a + 1 && result2 == a * 2\nfunc passOn(a int) (int, int) { return two(a) }"},
	{"spread", "// @ ensures -1000 < a && a < 1000 && -1000 < b && b < 1000 ==> result == a*10 + b\nfunc spread(a, b int) int { return a*10 + b }"},
	{"three", "// @ ensures -1000 < a && a < 1000 ==> x == a && y == a + 1 && z == a + 2\nfunc three(a int) (x, y, z int) {\n\tx, y = a, a+1\n\tz = y + 1\n\treturn\n}"},
	{"look", "func look(m map[string]int, k string) (v int, ok bool) {\n\tv, ok = m[k]\n\treturn\n}"},
	{"firstWord", "func firstWord(s string) (word string, ok bool) {\n\tif s == \"\" {\n\t\treturn \"none\", false\n\t}\n\tfor i := 0; i < len(s); i++ {\n\t\tif s[i] == ' ' {\n\t\t\treturn s[:i], true\n\t\t}\n\t}\n\treturn s, true\n}"},
	{"cutAt", "// @ requires ownsAll(b) && 0 <= n && n <= len(b)\n// @ ensures ownsAll(result) && ownsAll(result2) && len(result) == n && len(result2) == old(len(b)) - n\nfunc cutAt(b []byte, n int) ([]byte, []byte) { return b[:n], b[n:] }"},
	{"flip", "// @ ensures result.X == r.Y && result.Y == r.X\nfunc flip(r R) R {\n\tr.X, r.Y = r.Y, r.X\n\treturn r\n}"},
	{"flipIf", "// @ ensures result2 == b && (b ==> result.X == r.Y) && (!b ==> result.X == r.X)\nfunc flipIf(r R, b bool) (out R, done bool) {\n\tout = r\n\tif b {\n\t\tout = flip(r)\n\t\tdone = true\n\t}\n\treturn out, done\n}"},
	{"NU", "type NU uint64\n\n// @ ensures n == NB2 ==> result == \"two\"\nfunc (n NU) name() string {\n\tswitch n {\n\tcase NA2:\n\t\treturn \"one\"\n\tcase NB2:\n\t\treturn \"two\"\n\t}\n\treturn \"more\" + strconv.Itoa(int(n))\n}\n\n// @ preserves n != nil && owns(*n)\n// @ ensures old(*n) < 1000 ==> *n == old(*n) + 1\nfunc (n *NU) up() { *n++ }"},
	{"NC", "const (\n\tNA2 NU = 1 << iota\n\tNB2\n\tNC\n)"},
	{"NA2", "// NA2 stands beside NC."},
	{"NB2", "// NB2 stands beside NC."},
	{"WN", "type WN struct {\n\tid NU\n\tks []NU\n}"},
	{"inc", "// @ preserves m != nil && owns(m)\n// @ ensures old(m[k]) < 1000 ==> m[k] == old(m[k]) + 1\nfunc (m NM) inc(k string) { m[k]++ }"},
	{"RW", "type RW []byte\n\n// @ preserves ownsAll(r) && len(r) >= 1\n// @ ensures r[0] == b\nfunc (r RW) first(b byte) { r[0] = b }\n\n// @ ensures result == len(r)\nfunc (r RW) size() int { return len(r) }\n\n// @ preserves r != nil && owns(*r)\n// @ requires len(*r) >= 1\n// @ ensures len(*r) == old(len(*r)) - 1\nfunc (r *RW) cut() { *r = (*r)[1:] }"},
	{"ticks", "const ticks uint32 = 4 * 5"},
	{"LBL", "const LBL = \"l\" + \"bl\""},
	{"findR", "// @ preserves ownsAll(l)\nfunc findR(l []*R, x int) (*R, error) {\n\tfor _, r := range l {\n\t\tif r.X == x {\n\t\t\treturn r, nil\n\t\t}\n\t}\n\treturn nil, errA\n}"},
	{"pairOf", "// @ ensures result != nil && result2 != nil && owns(result.X) && owns(result2.X) && owns(result.Y) && owns(result2.Y)\n// @ ensures result.X == a && result2.X == a\nfunc pairOf(a int) (*R, *R) { return &R{X: a}, &R{X: a} }"},
	{"KQ", "type KQ struct{ q *Q }\n\n// @ preserves k != nil && owns(k.q)\n// @ ensures result == k.q && k.q == old(k.q)\nfunc (k *KQ) part() *Q { return k.q }"},
	{"rest", "// @ requires len(l) > 0 && ownsAll(l)\n// @ ensures ownsAll(result) && len(result) == old(len(l)) - 1 && result2 == old(l[0])\nfunc rest(l []int) (tail []int, head int) {\n\thead = l[0]\n\ttail = l[1:]\n\treturn\n}"},
	{"whoIs", "func whoIs(_ int, rlm realm) address { return rlm.Previous().Address() }"},
	{"byWhom", "var byWhom address"},
	{"errNot", "var errNot = errors.New(\"not\")"},
	{"setBy", "// @ ensures result != nil ==> byWhom == old(byWhom)\nfunc setBy(n int, rlm realm) error {\n\tif n > 4 || byWhom != rlm.Previous().Address() {\n\t\treturn errNot\n\t}\n\tbyWhom = rlm.Address()\n\treturn nil\n}"},
	{"isOdd", "// @ ensures n >= 0 ==> result == (n % 2 == 1)\nfunc isOdd(n int) bool { return n%2 != 0 }"},
	{"words2", "// @ ensures ownsAll(result) && len(result) == 2\nfunc words2(n int) []string {\n\tif n > 4 {\n\t\treturn []string{\"big\", \"one\"}\n\t}\n\treturn []string{\"s\", \"\"}\n}"},
	{"count2", "// @ preserves readsAll(l)\nfunc count2(l []string) int {\n\tn := 0\n\t// @ invariant readsAll(l)\n\tfor _, x := range l {\n\t\tif len(x) > 1 {\n\t\t\tn++\n\t\t}\n\t}\n\treturn n\n}"},
	{"keep2", "// @ ensures (result == nil) == (err == nil)\nfunc keep2(err error) error { return err }"},
	{"who2", "// @ ensures n > 9 ==> result == \"\" && result2 != nil\n// @ ensures n <= 9 ==> result == \"g1a\" && result2 == nil\nfunc who2(n int) (a address, err error) {\n\tif n > 9 {\n\t\treturn \"\", errA\n\t}\n\ta = \"g1a\"\n\treturn a, nil\n}"},
	{"any2", "// @ preserves readsAll(l)\nfunc any2(a address, l ...address) int {\n\t// @ invariant readsAll(l)\n\tfor i, x := range l {\n\t\tif x == a {\n\t\t\treturn i + 1\n\t\t}\n\t}\n\treturn 0\n}"},
	{"drop2", "// @ requires ownsAll(l) && 0 <= i && i < len(l)\n// @ ensures ownsAll(result) && len(result) == old(len(l)) - 1\nfunc drop2(l []address, i int) []address {\n\tout := make([]address, 0, len(l))\n\t// @ invariant ownsAll(l) && ownsAll(out) && 0 <= j && j <= len(l) && len(out) == ite(j > i, j - 1, j) && len(l) == old(len(l))\n\tfor j := 0; j < len(l); j++ {\n\t\tif j != i {\n\t\t\tout = append(out, l[j])\n\t\t}\n\t}\n\treturn out\n}"},
	{"wide", "// @ ensures 0 <= n && n < 1000 ==> result == n\nfunc wide(n int) uint64 { return uint64(n) }"},
	{"raise2", "// @ requires ownsAll(l)\n// @ ensures ownsAll(result) && len(result) == old(len(l))\nfunc raise2(l []uint64, by uint64) []uint64 {\n\t// @ invariant ownsAll(l) && 0 <= i && i <= len(l) && len(l) == old(len(l))\n\tfor i := 0; i < len(l); i++ {\n\t\tl[i] += by\n\t}\n\treturn l\n}"},
	{"halves", "// @ ensures a == n / 2 && b == n - n / 2\nfunc halves(n uint64) (a, b uint64) {\n\ta = n / 2\n\treturn a, n - a\n}"},
	{"negate", "// @ ensures -1000 < n && n < 1000 ==> result == -n\nfunc negate(n int64) int64 { return -n }"},
	{"span", "type span int64"},
	{"minute", "const minute = 60 * span(1)"},
	{"hour", "const hour span = 60 * minute"},
	{"G2", "type G2 struct{ rows [][]string }\n\n// @ preserves g != nil && ownsAll(g.rows)\n// @ ensures len(g.rows) == old(len(g.rows)) + 1\nfunc (g *G2) grow2(s string) { g.rows = append(g.rows, []string{s}) }"},
	{"marks2", "// @ preserves readsAll(l)\n// @ ensures result != nil && owns(result)\nfunc marks2(l ...string) map[string]bool {\n\tm := make(map[string]bool, len(l))\n\t// @ invariant readsAll(l) && m != nil && owns(m)\n\tfor _, x := range l {\n\t\tm[x] = true\n\t}\n\treturn m\n}"},
	{"ID2", "type ID2 uint64\n\n// @ ensures result == (id != 0)\nfunc (id ID2) ok() bool { return id != 0 }\n\nfunc (id ID2) hex() string { return strconv.FormatUint(uint64(id), 16) }"},
	{"T2", "type T2 struct {\n\tid   ID2\n\tn    []uint64\n\twho  address\n\ttags []string\n}\n\n// @ preserves t != nil && owns(t.who)\n// @ ensures result == t.who && t.who == old(t.who)\nfunc (t *T2) owner2() address { return t.who }"},
	{"rows2", "// @ ensures ownsAll(result) && len(result) == 2\nfunc rows2(n int) []R { return []R{{X: n}, {n + 1, 2}} }"},
	{"rows3", "// @ ensures result2 ==> ownsAll(result)\nfunc rows3(n int) ([]R, bool) {\n\tif n > 5 {\n\t\treturn nil, false\n\t}\n\treturn []R{{n, n}}, true\n}"},
	{"total2", "// @ preserves readsAll(l)\nfunc total2(l []R) int {\n\tn := 0\n\t// @ invariant readsAll(l)\n\tfor _, r := range l {\n\t\tn += r.X\n\t}\n\treturn n\n}"},
	{"label2", "func label2(a, b string) string {\n\tif b == \"\" {\n\t\tb = a[:1]\n\t}\n\treturn a + \"/\" + b\n}"},
	{"four", "// @ ensures result == n && result2 == 3 && result3 == (n > 4)\nfunc four(n int) (int, int, bool, string) { return n, 3, n > 4, \"ab\" }"},
	{"min2", "// @ ensures result <= a && result <= b && (result == a || result == b)\nfunc min2(a, b uint8) uint8 {\n\tif a < b {\n\t\treturn a\n\t}\n\treturn b\n}"},
	{"K2", "type K2 string\n\n// @ ensures result == (k == KA || k == KB)\nfunc (k K2) known() bool { return k == KA || k == KB }"},
	{"KA", "const (\n\tKA K2 = \"a\"\n\tKB K2 = \"bb\"\n\tKC    = K2(\"cc\")\n)"},
	{"KB", "// KB stands beside KA."},
	{"KC", "// KC stands beside KA."},
	{"kinds2", "// @ preserves readsAll(l)\nfunc kinds2(l ...K2) string {\n\ts := \"\"\n\t// @ invariant readsAll(l)\n\tfor _, k := range l {\n\t\ts += string(k)\n\t}\n\treturn s\n}"},
	{"yes2", "// @ preserves readsAll(l)\nfunc yes2(l []bool) (n int) {\n\t// @ invariant readsAll(l)\n\tfor _, b := range l {\n\t\tif b {\n\t\t\tn++\n\t\t}\n\t}\n\treturn\n}"},
	{"check3", "// @ ensures n > 5 || s == \"\" ==> result != nil\nfunc check3(n int, s string) error {\n\tswitch {\n\tcase n > 5:\n\t\treturn errA\n\tcase s == \"\":\n\t\treturn errB\n\t}\n\treturn nil\n}"},
	{"table2", "var table2 = [4]uint64{2, 3, 5, 7}"},
	{"names2", "var names2 = []string{\"ab\", \"c\"}"},
	{"start2", "var start2 = address(\"g1start\")"},
	{"hello2", "var hello2 = label2(\"h\", \"i\")"},
	{"size2", "var size2 = int64(wide(7))"},
	{"evens3", "// @ ensures n >= 0 && m >= 0 ==> result == (n % 2 == 0 && m % 2 == 0)\nfunc evens3(n, m int) bool {\n\tif isOdd(n) {\n\t\treturn false\n\t}\n\treturn !isOdd(m)\n}"},
	{"even3", "func even3(a address) bool { return evens3(len(string(a)), 2) }"},
	{"pick3", "// @ ensures ownsAll(result)\nfunc pick3(n int) []string {\n\tif n > 5 {\n\t\treturn wordsOf(\"a\", \"bc\")\n\t}\n\treturn words2(n)\n}"},
	{"S3", "type S3 struct {\n\tn   int\n\tok  bool\n\terr error\n\tby  address\n}\n\n// @ preserves s != nil && owns(s.err)\n// @ ensures (result == nil) == (s.err == nil)\nfunc (s *S3) why() error {\n\tif s.err != nil {\n\t\treturn s.err\n\t}\n\treturn nil\n}"},
	{"mk3", "func mk3() S3 { return S3{by: \"g1mk\"} }"},
	{"sign3", "// @ ensures n > 0 ==> result == 1\n// @ ensures n < 0 ==> result == -1\nfunc sign3(n int64) int64 {\n\tif n == 0 {\n\t\treturn 0\n\t}\n\tout := int64(1)\n\tif n < 0 {\n\t\tout = -out\n\t}\n\treturn out\n}"},
	{"level3", "// @ ensures n <= 9 ==> result == 1\nfunc level3(n uint32) uint32 {\n\tvar l uint32\n\tl = 1\n\tm := n\n\t// @ invariant n <= 9 ==> m <= 9 && l == 1\n\tfor m > 9 {\n\t\tm /= 10\n\t\tl++\n\t}\n\treturn l\n}"},
	{"seen3", "func seen3(s string, n int) (found, small bool) {\n\tsmall = n < 5\n\tfor i := 0; i < len(s); i++ {\n\t\tif s[i] == 'b' {\n\t\t\tfound = true\n\t\t\treturn\n\t\t}\n\t}\n\treturn found, small\n}"},
	{"most3", "// @ requires ownsAll(l) && len(l) > 0\n// @ ensures ownsAll(result) && len(result) == old(len(l)) - 1 && len(result) <= cap(result)\nfunc most3(l []R) ([]R, int) { return l[1:], len(l) }"},
	{"parts3", "// @ ensures ownsAll(result) && (result2 ==> len(result) > 1)\nfunc parts3(s string) ([]string, bool) {\n\tl := strings.Split(s, \":\")\n\treturn l, len(l) > 1\n}"},
	{"flag3", "// @ ensures result == (a && !b)\nfunc flag3(a, b bool) bool { return a && !b }"},
	{"size3", "// @ ensures len(a) < 1000 && len(b) < 1000 ==> result == len(a) * 10 + len(b)\nfunc size3(a, b string) int { return len(a)*10 + len(b) }"},
	{"kinds3", "// @ ensures ownsAll(result) && len(result) == 3\nfunc kinds3() []K2 { return []K2{KA, KB, KC} }"},
	{"later3", "// @ ensures ownsAll(result) && len(result) == 2\nfunc later3(n int) ([]uint64, uint64) {\n\tl := []uint64{uint64(n), 1 << 40}\n\tl[1] = l[0] + 2\n\treturn l, l[1]\n}"},
	{"atLeast", "// @ preserves p != nil && owns(*p)\n// @ ensures result == p && *p == old(*p) && result2 == (*p >= n)\nfunc atLeast(p *int, n int) (*int, bool) { return p, *p >= n }"},
}

var (
	newName   = regexp.MustCompile(`\$[a-z]\b`)
	twistWord = regexp.MustCompile(`##|#`)
)

// sharedTwists are outside the tested range, nearly all because they hold one
// object in two places: only the run beside the VM reads them.
var sharedTwists = []string{
	"$m := map[string]struct{}{}\n$m[\"a\"] = struct{}{}\n$m[\"a\"] = struct{}{}\n$m[\"b\"] = struct{}{}\nif _, $b := $m[\"a\"]; $b {\n\tzz += 100\n}\ndelete($m, \"a\")\nzz += len($m)",
	"$t := &T2{id: #}\n$t.tags = []string{\"a\"}\n$l := $t.tags\n$t.tags = append($t.tags, \"b\")\nzz += len($l)*10 + len($t.tags)",
	"$l := []int{#, #}\n$t := &J{q: &$l}\n(*$t.q)[1] = ##\nzz += $l[1]\n*$t.q = []int{#}\nzz += len($l)*100 + $l[0]",
	"$a, $b := #, #\n$l := []*int{&$a, &$b}\n*$l[0] += ##\n$l[0], $l[1] = $l[1], $l[0]\n*$l[0]++\nzz += $a*100 + $b",
	"$w := &WL{tags: []string{\"a\", \"b\"}}\n$w.tags = append($w.tags, \"c\")\n$w.tags = wordsOf($w.tags...)\n$w.tags[0] = \"zz\"\nfor $i, $x := range $w.tags {\n\tzz += len($x)*10 + $i\n}",
	"$l := [][]byte{[]byte(\"ab\"), {1, #}}\n$k := $l[1]\n$k[0] = ##\n$l[0] = $k\nfor $i, $x := range $l {\n\tzz += int($x[0]) * ($i + 1)\n}",
	"$a, $b := cutAt([]byte(\"abcd\"), 1)\n$a[0] = ##\n$b[0] = #\nzz += int($a[0]) + int($b[0])*100 + len($b)*10",
	"$l := []*R{{#, #}, {##, #}, {#, #}}\nvar $p *R\nfor _, $x := range $l {\n\tif $x.X > 9 {\n\t\t$p = $x\n\t}\n}\n$p.Y = ##\nzz += $l[1].Y*100 + $l[0].X",
	"$l, $k := []*R{{#, #}}, []*R{{#, #}, {#, ##}}\n$l = append($l, $k...)\n$k[1].X = ##\nzz += $l[2].X*100 + len($l)",
	"$l := []*R{{#, #}, {#, #}}\n$p, $e := findR($l, $l[1].X)\nif $e == nil {\n\t$p.X = ##\n}\nif _, $f := findR($l, 999); $f != nil {\n\tzz += 10000\n}\nzz += $l[0].X*100 + $l[1].X",
	"$h := &KQ{q: &Q{x: #}}\n$h.q.cnt = 5\n$a := $h.q.Add(#)\n$h.part().x = ##\nzz += $a*100 + $h.q.x",
	"$h := &KQ{q: &Q{x: #}}\n$q := $h.part()\n$h.q = &Q{x: ##}\n$q.x++\nzz += $h.q.x*100 + $q.x",
	"$a := arr4(##)\n$b := $a[:]\n$b[0] = 3\n$c := $a[1:3]\n$c[1] = #\nzz += int($a[0]) + int($a[1])*10 + int($a[2])*1000",
	"$g, $h := R{#, #}, R{#, #}\n$p := &$g\nfor $i := 0; $i < 2; $p.X = ## {\n\t$i++\n\tif $i == 2 {\n\t\t$p = &$h\n\t\tcontinue\n\t}\n}\nzz += $g.X*100 + $h.X",
	"$a, $b := #, #\n$p, $q := &$a, &$b\n*$p, *$q = *$q, *$p\n$p = $q\n*$p += 10\nzz += $a*100 + $b",
	"$l := []int{#, #}\n$k := $l\n$p := &$l\n*$p = (*$p)[1:]\n(*$p)[0] = ##\nzz += $k[1]*10 + len($l)",
	"$m := map[int]int{1: #}\n$p := &$m\n(*$p)[2] = ##\n$k := $m\n*$p = map[int]int{3: #}\nzz += len($m)*1000 + $m[3]*100 + $m[2] + $k[2]",
	"$r, $c := rest([]int{#, ##, #})\n$r[0] = $c\nzz += $r[0]*100 + $r[1]\n$k, _ := rest($r)\n$k[0] = ##\nzz += $r[1] * 10000",
}

var allTwists = slices.Concat(twists, sharedTwists)

// callerTwists ask who calls and where this runs: only a realm's program,
// whose bodies have cur, gets one.
var callerTwists = []string{
	"$a := cur.Previous().Address()\nif $a == cur.Previous().Address() {\n\tzz += #\n}",
	"if cur.PkgPath() == \"gno.land/r/gnoprove/pg\" {\n\tzz += #\n} else {\n\tzz += ##\n}",
	"if unsafe.CurrentRealm().PkgPath() == cur.PkgPath() {\n\tzz += #\n}",
	"if unsafe.PreviousRealm().Address() == cur.Previous().Address() {\n\tzz += #\n} else {\n\tzz += ##\n}",
	"if cur.Previous().PkgPath() == \"\" {\n\tzz += #\n} else {\n\tzz += ##\n}",
	"if cur.Address() != cur.Previous().Address() {\n\tzz += #\n}",
	"$d := runtime.ChainDomain()\nif cur.PkgPath() == $d+\"/r/gnoprove/pg\" {\n\tzz += #\n}",
	"$p := cur.Previous().PkgPath()\nzz += len($p) - len(cur.Previous().PkgPath())",
	"$w := whoIs(#, cur)\nif $w == cur.Previous().Address() {\n\tzz += #\n}",
	"byWhom = \"\"\nif byWhom == \"\" {\n\tbyWhom = cur.Previous().Address()\n}\nif byWhom == cur.Previous().Address() {\n\tzz += #\n}",
	"byWhom = cur.Previous().Address()\nbyWhom = cur.Address()\nif byWhom == cur.Previous().Address() {\n\tzz += ##\n}",
	"byWhom = address(\"g1#\")\nif setBy(#, cur) != nil && byWhom == \"g1#\" {\n\tzz += ##\n}\nzz += len(string(byWhom))",
}

// twist writes one of them, and notes what it names for twistDecl.
func (g *rgen) twist(t string) {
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
		text = strings.ReplaceAll(text, "preserves g != nil && ", "preserves g != nil && owned(g) && ")
		text = strings.ReplaceAll(text, "preserves s != nil && ", "preserves s != nil && owned(s) && ")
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
	i, place := id%len(allTwists), id/len(allTwists)%twistPlaces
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
	g.line("\nfunc "+head, id) // source puts the promise where this line starts
	g.depth = 1
	if place != 4 {
		g.line("zz := 0")
	}
	if before != "" {
		g.line("%s", before)
		g.depth++
	}
	g.twist(allTwists[i])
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
