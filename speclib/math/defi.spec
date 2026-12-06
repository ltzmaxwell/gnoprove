// Nonlinear DeFi math helper specifications backed 1-to-1 by machine-checked
// Lean 4 theorems in examples/lean-spike/GnoMath.lean (zero sorry, zero warnings).
// Use these pure mathematical specs in contracts/ghost reasoning where SMT
// solvers like Z3 otherwise stall on symbolic nonlinear multiplication/division.

pure func ammSwapOut(x int64, y int64, dx int64) int64
  requires x > 0 && y > 0 && dx >= 0
  ensures  result >= 0 && result < y
  ensures  x * y <= (x + dx) * (y - result)
  ensures  dx == 0 ==> result == 0

pure func bpsFee(amount int64, feeBps int64) int64
  requires amount >= 0 && feeBps >= 0 && feeBps <= 10000
  ensures  result >= 0 && result <= amount
  ensures  feeBps == 0 ==> result == 0
  ensures  feeBps == 10000 ==> result == amount

pure func lpShareValue(shares int64, reserve int64, totalShares int64) int64
  requires totalShares > 0 && shares >= 0 && shares <= totalShares && reserve >= 0
  ensures  result >= 0 && result <= reserve
  ensures  shares == 0 ==> result == 0

pure func linearVesting(totalGrant int64, elapsed int64, duration int64) int64
  requires totalGrant >= 0 && duration > 0 && elapsed >= 0 && elapsed <= duration
  ensures  result >= 0 && result <= totalGrant
  ensures  elapsed == 0 ==> result == 0
  ensures  elapsed == duration ==> result == totalGrant
