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

// A blank target in a comma-ok type assertion or map read (`_, ok := ...`)
// allocates a throwaway Viper temporary that is never read again. It must not
// enter t.locals and make a later opaque call refuse with "its Go type is
// unknown", while live state is still forgotten across the call.
func TestOpaqueForgetIgnoresBlankSlotAndRecoverTemps(t *testing.T) {
	got, errs := translateSrc(t, `package p

type Hook interface{ Ping() }
type Box struct{ N int }

var count int

func Bump() { count++ }

func Check(m map[string]*Box, h Hook) int {
	if _, ok := m["k"]; ok {
		h.Ping()
	}
	return count
}
`)
	if len(errs) != 0 {
		t.Fatalf("unexpected refusals for blank comma-ok slot before opaque call: %v", errs)
	}
	body := got[strings.Index(got, "method Check("):]
	if !strings.Contains(body, "exhale acc(globals().glob_count, ") {
		t.Errorf("global count was not forgotten after h.Ping():\n%s", body)
	}

	// recover() refuses the function on its own; its placeholder temporary must
	// not leak into t.locals and add a spurious "its Go type is unknown" error.
	_, recErrs := translateSrc(t, `package p

func Catch() string {
	r := recover()
	if err, ok := r.(error); ok {
		return err.Error()
	}
	return ""
}
`)
	if len(recErrs) == 0 {
		t.Fatal("recover() was not refused")
	}
	for _, e := range recErrs {
		if strings.Contains(e, "its Go type is unknown") {
			t.Errorf("spurious unknown-type temp refusal after recover(): %s", e)
		}
	}
}
