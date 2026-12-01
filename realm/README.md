# r/ltzmaxwell/proofs

A registry of proof certificates for Gno packages: what a `gnoprove` run
established about a package's source, and everything that run did not
cover.

It is a **signed claims board**, not an on-chain proof checker. Two facts
make the stronger thing impossible today, and both are stated in every
badge the realm renders rather than left for a reader to discover:

- A realm cannot read another package's source (nothing in
  `gnovm/stdlibs/chain` returns it), so the registry cannot check `SrcHash`
  against the package a claim names. That binding holds only as far as
  someone checks it through the `vm/qfile` query.
- A solver cannot run in the VM, so the proof itself is never replayed on
  chain. What backs a claim is that the certificate names the prover
  revision, the solver image by digest and the source hash, so anyone can
  run `gnoprove -recheck` and falsify it.

Claims are keyed by attester, so an attester can only spam their own name,
and two attesters disagreeing about one package both appear -- the realm
has no grounds to pick a winner.

## Filing a claim

```sh
gnoprove -cert cert.json -pkgpath gno.land/p/nt/ownable/v0 -excerpt ownable.gno
gnoprove -callargs cert.json        # prints the gnokey maketx call
```

`AttestFields` takes the certificate flattened into primitives because
`MsgCall` builds no struct arguments; `Attest` takes the struct and is for
realm callers.

## Using a badge

```go
func Render(path string) string {
    return proofs.Badge("gno.land/p/nt/ownable/v0") + "\n" + body()
}
```

The badge states the weakest link, never the headline: the premises, the
assumed contracts, the excerpt caveat and the unchecked binding all survive
into the line a reader sees.

## Next

A bond on `Attest` and a `Challenge` that moves it to whoever produces a
counter-run; then a canonical `MemPackage.Hash()` and a
`chain.PackageHash(pkgPath)` native, which is what would let `Attest` reject
a claim whose source hash does not match the deployed package -- the
difference between a database and a chain feature.
