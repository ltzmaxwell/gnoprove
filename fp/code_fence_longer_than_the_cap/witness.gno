package codefencelongerthanthecap

import "chain/markdown"

// @ use "std/markdown"

// @ ensures result >= 2000
func F() int { return len(markdown.CodeFence("x", 2000)) }
