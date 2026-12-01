// The overflow oracle: every clause gnoprove's std/overflow module
// assumes, restated as a Gno assertion and run on the real VM. Only
// operands that do not overflow for the clauses; flags_test.gno runs the
// nopanic flags on both sides of each bound.
package overflow
