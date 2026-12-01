package main

import (
	"reflect"
	"strings"
	"testing"
)

const fnVpr = `function measured(a: Seq[Int]): Int
  decreases |a|
{
  |a| == 0 ? 0 : measured(a[1..])
}

function oneStepped(): Seq[Int]
  decreases
{ Seq[Int]() }

function flat(a: Int, b: Int): Int
  requires b != 0
{ measured(Seq(a)) + b }

predicate between(x: Ref) { acc(x.f) && flat(1, 2) == 0 }

function loop(n: Int): Int
{ loop(n) }

function ping(n: Int): Int
{
  pong(n)
}

function pong(n: Int): Int
{ ping(n) + uninterp(n) }

function uninterp(n: Int): Int
  ensures result >= 0

method m()
{
}
`

// Every function is accounted for: measured, one step, flat, recursive
// (directly and mutually), and the bodiless one only in the count.
// The predicate after flat calls flat: a body not cut there makes flat recursive.
func TestFunctionMeasures(t *testing.T) {
	want := []string{
		"flat: terminates (not recursive, no measure needed)",
		"loop: NO TERMINATION PROOF (recursive, no decreases clause; an unsound axiom if it does not terminate)",
		"m: NO TERMINATION PROOF (no decreases clause; proved only if it returns)",
		"measured: |a|",
		"oneStepped: (no measure: terminates in one step)",
		"ping: NO TERMINATION PROOF (recursive, no decreases clause; an unsound axiom if it does not terminate)",
		"pong: NO TERMINATION PROOF (recursive, no decreases clause; an unsound axiom if it does not terminate)",
		"1 bodiless function (uninterpreted, nothing runs)",
	}
	if got := measuresOf(fnVpr); !reflect.DeepEqual(got, want) {
		t.Errorf("measuresOf:\n got %q\nwant %q", got, want)
	}
}

func TestTerminatesLineCountsBodiless(t *testing.T) {
	line := terminatesLine(measuresOf(fnVpr))
	if !strings.HasPrefix(line, "TERMINATES (every Viper method and function), and what bounds the work: ") {
		t.Errorf("prefix: %q", line)
	}
	if !strings.HasSuffix(line, "; 1 bodiless function (uninterpreted, nothing runs)") {
		t.Errorf("bodiless count missing: %q", line)
	}
	if strings.Contains(line, "uninterp:") || strings.Contains(line, "functions not covered") {
		t.Errorf("bodiless function named or old wording kept: %q", line)
	}
}
