// The frame oracle. Every claim gnoprove's std/realm module makes
// about a realm is restated here as a Gno assertion and run on the
// real VM. The model is hand-written, so this is the only thing
// standing between a plausible frame model and a wrong one -- and a
// wrong frame model proves false authorization, which is the worst
// failure this project has available.
package frame
