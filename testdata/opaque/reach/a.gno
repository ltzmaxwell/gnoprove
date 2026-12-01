package reach

import (
	"strings"

	"x/olib"
)

// @ use "std/strings"

type S struct{ X int }

type I interface{ M() }

func kindA() { olib.Fire(&olib.T{}) }

func kindB() { sib() }

func kindC(f func()) { f() }

func kindD(i I) { i.M() }

// no body: dropped
func refusedFn()

func kindE() { refusedFn() }

func via1() { kindA() }

func via2() { via1() }

func (s *S) Fire() { kindB() }

func viaMethod(s *S) { s.Fire() }

func recA(n int) {
	if n > 0 {
		recB(n - 1)
	}
}

func recB(n int) {
	recA(n)
	kindC(nil)
}

func selfRec(n int) {
	if n > 0 {
		selfRec(n - 1)
	}
}

func viaLit() {
	f := func() { kindD(nil) }
	_ = f
}

// @ ensures res0 == 1
func pure() int { return 1 }

// @ ensures res0 == 2
func callsPure() int { return pure() + 1 }

func libOnly(s string) bool { return strings.Contains(s, "x") }
