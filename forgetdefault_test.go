package main

import (
	"strings"
	"testing"
)

// Any call that may come back in forgets everything but private locals,
// whatever made it dynamic: a contracted interface method (error.Error)
// included. Keeping a fact needs a reason, not a missing writer.
func TestReenteringCallForgetsByDefault(t *testing.T) {
	got, _ := translateSrc(t, `package p

var E error
var price int

func SetPrice(n int) { price = n }

func Msg() string {
	s := E.Error()
	return s + "x"
}

func Read() int {
	_ = E.Error()
	return price
}
`)
	body := got[strings.Index(got, "method Read("):]
	call := strings.Index(body, "error_Error(")
	if call < 0 {
		t.Fatalf("the call through error is gone; the test no longer reaches the forget:\n%s", body)
	}
	if !strings.Contains(body[call:], "exhale acc(globals().glob_price, ") ||
		!strings.Contains(body[call:], "opaque call: only private locals keep their facts") {
		t.Errorf("the call through error skips the full forget; only the exported-reach one ran:\n%s", body)
	}
}

// An addressed global's cell is made once and never replaced: the forget
// takes back its value, never the field naming the cell, or the share held
// on the value is stranded and every later read fails for the wrong reason.
func TestForgetKeepsGlobalCell(t *testing.T) {
	got, _ := translateSrc(t, `package p

type Hook interface{ Ping() }

var Public = 100
var Ptr = &Public

func Exported(h Hook) int {
	h.Ping()
	return Public
}
`)
	body := got[strings.Index(got, "method Exported("):]
	if !strings.Contains(body, "exhale acc(globals().glob_Public.ptr_Int, ") {
		t.Fatalf("Public's value is no longer forgotten across the call:\n%s", body)
	}
	if strings.Contains(body, "exhale acc(globals().glob_Public, ") {
		t.Errorf("the forget takes back the field naming Public's cell:\n%s", body)
	}
}
