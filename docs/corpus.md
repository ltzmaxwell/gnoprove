# The annotated corpus

`corpus/` is the checked-in source of the files the prover reads. It holds one
subdirectory per chain package path, mirroring the package's path under
`gno.land/`: `corpus/gno.land/p/nt/grc20/v0/`, `corpus/gno.land/r/gov/dao/`,
and so on. Each subdirectory contains the package's `.gno` files as they exist
on the chain, plus the `// @` lines the prover needs (`spec`s, `use`, premises),
and the `.vpr` goldens produced next to them. A few realm packages also keep
their certificate (`*.cert.json`) and small spec files beside the sources.
There is also the worked example `examples/checkpoint_votes.gno`, which the
same verbatim check holds to `gno.land/p/nt/checkpoint/v0`.

## The verbatim rule

A corpus file may differ from the chain file only by what a Go or GnoVM
compiler ignores as a comment. The annotations we add are `// @` lines; the
excerpt files may also carry a `/*@` ... `@*/` ghost block. Nothing else may
change: every remaining line (apart from the package clause and the import
block, which an excerpt may trim because it imports less than the whole
package) must appear unchanged in the upstream package. `check-verbatim.sh`
enforces this byte-for-byte: it strips the `// @` and other `//` lines and the
`/*@` ... `@*/` blocks, skips the package clause and import block, then fails
on any line not present in the upstream package's non-test `.gno` files at
`GNO_COMMIT`, printing the offending lines and the diff.

## How the checks use it

`sh check-verbatim.sh` walks a fixed table of `(corpus file, upstream package)`
pairs, resolves the gno checkout from `GNO` or `GNOROOT` (default `../gno`),
and applies the verbatim rule. Quarantined packages are addressed through
`../quarantined/gno.land/...`. Exit 0 means every corpus file is verbatim.

`sh check-readme.sh` keeps the README's coverage numbers honest without
hand-keeping them. It re-derives the front-end rows of the "Where it stands"
table from a fresh `-report` over the pinned checkout (`examples/gno.land/p`,
`examples/gno.land/r`, `gnovm/stdlibs`), checks that the corpus commit the
prose names is the one every corpus row was measured at, verifies that every
translated file lands in exactly one verdict row, and leaves the backend rows
to their stamps. The flagship table under the same section points at the
`corpus/<pkgpath>/` files; `check-verbatim.sh` guarantees those files are the
chain files plus the annotations.

## Bumping `GNO_COMMIT`

`GNO_COMMIT` is the single full sha of the gno tree the corpus is measured
against. To move it:

1. Re-copy: check out the new gno tree at the new sha, then copy each
   `corpus/<pkgpath>/<file>.gno` from that tree (git keeps history for the
   renames; `cp` the chain file over the corpus file).
2. Re-apply the `// @` lines: for each corpus file they are exactly the diff
   of that file against the chain file, so replay that diff onto the re-copied
   file (or re-add the annotation lines from the previous corpus file).
3. Re-run: `sh check-verbatim.sh`, `sh check-readme.sh`, `go test ./...`, and
   `bash .pe-acceptance.sh`. The `.vpr` goldens and certificates are the
   planner's to regenerate when the new chain files change what verifies.
