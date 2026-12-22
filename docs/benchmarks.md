# gnoprove — Standard CI Runner Speed & Memory Baseline

Measured on a standard GitHub-hosted **`ubuntu-24.04`** runner (not a developer
laptop) by [`.github/workflows/ci-benchmark.yml`](../.github/workflows/ci-benchmark.yml)
running [`scripts/bench-ci.sh`](../scripts/bench-ci.sh).

## Latest measured baseline (`4c76e3c`)

- **Run:** [GitHub Actions run #49540861402](https://github.com/ltzmaxwell/gnoprove/actions/runs/49540861402) (`2026-12-15 12:34 UTC`, exit 0)
- **Commit:** `4c76e3c`
- **Runner hardware:** `Linux 7.0.0-1018-aws x86_64` · 4 vCPU (`Intel(R) Xeon(R) 6975P-C`) · 15.3 GiB RAM · Docker 28.0.4
- **Solver:** `ghcr.io/viperproject/gobra@sha256:866c80ba6435841e106896f414a4a38cda71e4bb85de25e9bd00bc2d718843f4` · Z3 `5.3.3`
- **Cold Docker image pull:** **4.8s**
- **Method:** Cold runs (`-no-cache`), one prover container at a time, `-verify -vacuity`; peak memory sampled continuously from Docker container cgroup stats (`docker stats --no-stream` on active `gnoprove-*` containers, measuring the full Silicon JVM + Z3 container footprint rather than the Go CLI wrapper).

These are the verdicts of commit `4c76e3c`, kept for the timings. On the current code the `gnoswap` row and both `gno-realms` rows do **not** prove ([GnoSwap](../examples/gnoswap/README.md#what-proves-today), [IBC](../examples/aib-ibc/README.md#what-proves-today)).

| Target | Flags | Verdict | Viper lines | Wall time (cold) | Peak container RAM |
| --- | --- | --- | ---: | ---: | ---: |
| `docs/golden/ownable/ownable.gno` | inline | `verified 4 functions` | 355 | 27.2s | 415 MiB |
| `docs/golden/grc20/grc20.gno` | inline | `verified 10 functions` | 960 | 25.4s | 562 MiB |
| `docs/golden/avl/avl.gno` | inline | `verified 20 functions` | 2,390 | 139.5s | 2.28 GiB |
| `gno.land/p/nt/ownable2step/v0` (upstream `gnolang/gno`) | `-spec -strict-ai` | `verified 8 functions` | 627 | 15.1s | 440 MiB |
| `gnoswap` `p/gnoswap/rbac/v1` | `-spec -strict-ai` | `verified 30 functions` | 1,641 | 29.1s | 762 MiB |
| `allinbits/gno-realms` `p/aib/authority/v0` | `-spec -speclib` | `verified 8 functions` | 836 | 17.2s | 455 MiB |
| `allinbits/gno-realms` `r/aib/ibc/core/admin.gno` | `-spec -speclib` | `verified 24 functions` | 1,638 | 26.1s | 677 MiB |

## Sizing guidance for CI teams

- **Typical package/realm PR gate (8–30 functions):** **15–30s** cold wall time and **440–762 MiB** peak container RAM on a standard 4 vCPU / 16 GiB `ubuntu-24.04` runner (plus ~5s cold image pull).
- **Recursive tree / heavy quantified invariants (`avl.gno`, 20 functions):** ~2m20s cold and **2.28 GiB** peak container RAM.
- **Concurrency rule:** Run **one prover container at a time** per runner (never run two Silicon containers concurrently on an 8 GiB machine).

## Reproducing

```sh
GNOROOT=/path/to/gno \
GNOSWAP=/path/to/gnoswap \
AIB_REALMS=/path/to/gno-realms \
  bash scripts/bench-ci.sh
```

Or trigger `.github/workflows/ci-benchmark.yml` via `workflow_dispatch` on GitHub Actions.
