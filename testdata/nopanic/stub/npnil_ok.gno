package main

import "errors"

// @ ensures result == (v != nil)
// @ nopanic
func F(v any) bool { return v != nil }

// @ ensures result == (v == nil)
// @ nopanic
func G(v any) bool { return nil == v }

// @ nopanic
func H(err error) bool { return err != nil }

func main() { println(F(1), G(nil), H(errors.New("x"))) }
