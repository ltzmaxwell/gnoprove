package main

import "strings"

/*@
assume func strings.ToUpper(s string) string
  nopanic
@*/

// @ nopanic
func F(s string) string { return strings.ToUpper(s) }

func main() { println(F("a")) }
