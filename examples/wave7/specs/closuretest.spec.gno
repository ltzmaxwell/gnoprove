// Sidecar specification for gno.land/r/demo/closuretest (unmodified upstream).
//
// Proves framing and state-access safety for closure-capturing globals
// (stepper, accumulator, count, history) under gnoprove's re-entrancy model.
package closuretest

// @ use "std/strconv"

// @ invariant ownsAll(history) && len(history) <= cap(history)

// @ ensures stepper != nil && accumulator != nil
// @ ensures len(history) == 0 && cap(history) == 10
func init()

// @ requires stepper != nil
// @ ensures  len(result) >= 7
func Step() string

// @ requires accumulator != nil
// @ ensures  len(result) >= 16
func Accumulate(val int) string

// @ ensures len(result) >= 29
func Render(_ string) string
