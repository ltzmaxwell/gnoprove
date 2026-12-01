// A struct whose only field is named v, used by value and never addressed:
// only the value encoding Box_v is declared, so no heap field Box_v exists
// and the two names never collide.
package demo

type Box struct{ v int }
