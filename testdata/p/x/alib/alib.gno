package alib

// No contracts on purpose.
type N struct{ G int }
type A struct{ F *N }

// Swap re-aims a.F at q.
func Swap(a *A, q *N) { a.F = q }
