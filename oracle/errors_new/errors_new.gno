// The errors.New oracle: the premise the translator records for every
// package-level `var ErrX = errors.New(...)` -- "ErrX is not nil" --
// restated as a Gno assertion and run on the real VM.
package errors_new
