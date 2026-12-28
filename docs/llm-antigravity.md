# LLM Session Log — Antigravity (`portfolio-zero-floats-given`)

This document summarizes the **Antigravity**-assisted implementation session for `portfolio-zero-floats-given`, along with the subsequent audit and local verification.

## Context and Goal

Implement a single-currency Go (`go 1.27.5`) portfolio rebalancer with zero floating-point arithmetic (`float32`/`float64`), satisfying `REQ-1`–`REQ-21` from `SPEC.md` and the conventions in `AGENTS.md`, using `github.com/shopspring/decimal v1.6.0` exclusively.

## 1. Implementation Summary

### `portfolio.go`
- **`Stock.CurrentPrice(price)`**: pure value-receiver validator that checks `price.IsPositive()`. If the price is not strictly positive, it returns `decimal.Zero, err` without mutating the receiver.
- **`Portfolio.Rebalance()`**:
  - Normalizes symbols via `strings.ToUpper(strings.TrimSpace(raw))`.
  - Validates zero-share holdings and zero-weight allocations.
  - Aggregates duplicate holdings and rejects duplicate allocations or conflicting prices (`!Equal`).
  - Requires an exact weight sum: `sum(Weight) == 1`.
  - Computes exact deltas using only decimal addition, subtraction, and multiplication.
  - Runs **Two-Sided Hamilton** rounding against `poolCents = buyTotal.Shift(2).Round(0)`.
  - Uses `decimal.NewFromBigInt(c.cents.BigInt(), -2)` to guarantee exact exponent `-2` without `int64` overflow risk.
  - Bounds `remaining := int(poolCents.Sub(baseSum).IntPart())` to `[0, len(candidates)]` since each fractional remainder is strictly `< 1`.
  - Emits `SELL` orders before `BUY` orders, sorted by normalized symbol ascending within each action.
  - Uses exact aggregated held shares for full-exit `SELL` orders (`!hasAlloc || weight.IsZero()`); otherwise uses `Amount.DivRound(Price, 8)`.
- Concise English comments document `shopspring/decimal`, the purity of `CurrentPrice`, exact add/sub/mul deltas, Two-Sided Hamilton rounding, and exact shares on full exits.

### `portfolio_test.go`
Implemented **11 top-level tests** and **24 subtests**, including the three requested extra tests:
- **`TestRebalanceWeightedThreeWaySplit`**: verifies splitting `$100.01` across `0.333 / 0.333 / 0.334` (`AAA $33.30`, `BBB $33.30`, `CCC $33.41`).
- **`TestRebalanceExtremeRemainingEqualsLen`**: validates the boundary case `remaining == len(sells)` with two `$1.008` sells (`poolCents = 202`, `remaining = 2`), emitting `S1 $1.01`, `S2 $1.01`, `B1 $2.02`.
- **`TestRebalanceSkewedMultiAssetInvariants`**: checks `totalBuy == totalSell`, `Amount > 0`, exponent `-2`, `Shares > 0`, deterministic ordering, rounding error `< $0.01`, and no sign flips against exact unrounded deltas.
- Exact held shares on full-exit `SELL` orders are covered in `TestRebalanceFullExitsExactShares`, `TestRebalancePurityAndDeterministicOrder`, and `TestRebalanceHamiltonEdgeCases/full-exit_dust_promoted_to_one_cent_keeps_exact_shares`.

### Dependencies
- `go.mod` pinned to `github.com/shopspring/decimal v1.6.0` on `go 1.27.5`.
- `go.sum` generated via `go mod tidy`.

## 2. Verification Results

### Static Checks and No-Float Enforcement
- `go vet ./...` → exit code `0` (no errors or warnings).
- `Select-String -Path *.go -Pattern '\bfloat(32|64)\b'` → `0` matches in `*.go`.

### Test Suite
- `go test -v -race ./...` → exit code `2` (`go: -race requires cgo; enable cgo by setting CGO_ENABLED=1`) because `CGO_ENABLED=0` in the local environment.
- `go test -v ./...` → exit code `0` (`ok portfolio`), with all **11 top-level tests** and **24 subtests** passing:
  - `TestStockCurrentPrice`
  - `TestRebalanceIllustrativeExample`
  - `TestRebalanceEmptyAndZeroValue` (6 subtests)
  - `TestRebalanceValidationErrors` (13 subtests)
  - `TestRebalanceDuplicateHoldingsAndScaleEqualPrices`
  - `TestRebalanceFullExitsExactShares`
  - `TestRebalanceHamiltonEdgeCases` (5 subtests)
  - `TestRebalanceWeightedThreeWaySplit`
  - `TestRebalanceExtremeRemainingEqualsLen`
  - `TestRebalanceSkewedMultiAssetInvariants`
  - `TestRebalancePurityAndDeterministicOrder`

## 3. Audit Follow-Ups (Minor Items)

`SPEC.md` Section 4.2 is already aligned with `decimal.NewFromBigInt(c.cents.BigInt(), -2)`. The remaining minor follow-ups before the initial commit are:

1. **`SPEC.md` (Section 1 & `REQ-20`)**:
   - Remove `"when implemented"` in Section 1.
   - Add a brief scope note on `REQ-20`: `Amount.DivRound(Price, 8)` assumes stock prices $\le \$2{,}000{,}000$ so a `$0.01` order does not round to `0` shares.
2. **`README.md`**:
   - Fix the usage snippet so it does not import `"portfolio"` inside a standalone `package main` block at the repo root.
   - Fix the pluralization `(1 shares)` → `(1 share)`.
   - Keep the `docs/llm-gemini.md` link updated once the real Gemini session log is saved in `docs/`.
3. **`docs/` cleanup**:
   - Remove `implementation_plan.md.metadata_5.json` (internal tool metadata).
   - If keeping `implementation_plan_6.md` as historical context, replace local `file:///D:/...` paths with relative links and mark it as the pre-implementation plan.
4. **`portfolio_test.go` (optional hardening)**:
   - In `TestRebalanceSkewedMultiAssetInvariants`, also assert the exact held shares for full-exit orders (`EXT` `3.125`, `ZRO` `2.25`).