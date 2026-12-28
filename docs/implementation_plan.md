# Implementation Plan — Portfolio Rebalancer (Go)

## Goal Description

Implement Fintual's Portfolio Rebalancer take-home in Go per [SPEC.md](file:///D:/PROYECTOS/FINTUAL/portfolio-zero-floats-given/SPEC.md) and [AGENTS.md](file:///D:/PROYECTOS/FINTUAL/portfolio-zero-floats-given/AGENTS.md):
- One cohesive `portfolio.go` implementing the public API (`Action`, `Stock`, `Holding`, `Allocation`, `Portfolio`, `Order`) and exact Two-Sided Largest Remainder (Hamilton) rebalancing using `github.com/shopspring/decimal` only.
- Comprehensive `portfolio_test.go` covering `REQ-1`–`REQ-21` and the full edge-case matrix with zero `float32`/`float64` usage.

`SPEC.md` has already been written. **No Go code has been written yet.**

## User Review Required

> [!IMPORTANT]
> Approve this plan (or reply with any spec adjustments to [SPEC.md](file:///D:/PROYECTOS/FINTUAL/portfolio-zero-floats-given/SPEC.md)) before Go implementation begins.

## Proposed Changes

### Dependency Setup

#### [MODIFY] [go.mod](file:///D:/PROYECTOS/FINTUAL/portfolio-zero-floats-given/go.mod)
- Add `github.com/shopspring/decimal` via `go get github.com/shopspring/decimal` (no other external dependencies).

---

### Core Package (`portfolio`)

#### [NEW] portfolio.go
- Define constants & flat structs: `Action` (`ActionBuy = "BUY"`, `ActionSell = "SELL"`), `Stock{Symbol, Price}`, `Holding{Stock, Shares}`, `Allocation{Stock, Weight}`, `Portfolio{Holdings, Allocations}`, `Order{Symbol, Action, Amount, Shares}`.
- Implement pure `Stock.CurrentPrice(price decimal.Decimal) (decimal.Decimal, error)` checking `price.IsPositive()`.
- Implement pure `Portfolio.Rebalance() ([]Order, error)`:
  1. Normalize symbols (`strings.ToUpper(strings.TrimSpace(s))`) and validate holdings (non-empty symbol, `Price > 0`, `Shares >= 0`, price equality `p1.Equal(p2)`), aggregating duplicate holdings' `Shares`.
  2. Validate allocations (non-empty symbol, `Price > 0`, `Weight >= 0`, no duplicate normalized symbols, price equality across holdings & allocations).
  3. Enforce `sum(Weight) == 1` whenever either slice is non-empty; handle empty / zero-value early return with `[]Order{}, nil`.
  4. Compute exact deltas via add/sub/mul only (`V_i = S_i * P_i`, `T = sum(V_i)`, `G_i = T * W_i`, `D_i = G_i - V_i`).
  5. Partition into buy/sell sides, compute `poolCents = sum(buyDeltas).Shift(2).Round(0)`. Return `[]Order{}, nil` if `poolCents == 0`.
  6. Run shared helper `distributeHamilton(candidates, poolCents)` on each side (floor cents, remainder DESC, normalized `Symbol` ASC tie-break, `+1` cent to first `remaining`).
  7. Emit orders where `Amount > 0` (`decimal.New(cents, -2)`), using exact `heldShares` for full-exit `ActionSell` (`!hasAlloc || weight.IsZero()`) and `Amount.DivRound(Price, 8)` otherwise.
  8. Sort output `SELL` before `BUY`, then `Symbol` ASC.

```mermaid
flowchart LR
  A["Validate & normalize\nHoldings + Allocations"] --> B{"Empty or\nTotal == 0?"}
  B -- Yes --> Z["Return []Order{}, nil"]
  B -- No --> C["Exact deltas\nadd / sub / mul only"]
  C --> D["poolCents =\nroundHalfAway(sumBuy * 100)"]
  D --> E{"poolCents == 0?"}
  E -- Yes --> Z
  E -- No --> F["Two-Sided Hamilton\nSELL & BUY independently"]
  F --> G["Emit Amount > 0\nfull-exit exact Shares"]
  G --> H["Sort SELL < BUY,\nthen Symbol ASC"]
```

---

### Test Suite

#### [NEW] portfolio_test.go
- Table-driven unit tests covering every row of the edge-case matrix in [SPEC.md](file:///D:/PROYECTOS/FINTUAL/portfolio-zero-floats-given/SPEC.md) (`REQ-1`–`REQ-21`):
  - Validation errors (blank symbol, `Price <= 0` including zero-share/zero-weight, negative shares/weights, duplicate allocations, price conflicts, `sum(Weight) != 1`).
  - Scale-insensitive price equality (`100.0` vs `100.00`).
  - Normalization & duplicate holding aggregation.
  - Explicit `Weight == 0` full exit vs unallocated full exit (both dust omitted, dust promoted, and non-dust exact `Shares`).
  - Two-Sided Hamilton rounding: sub-half-cent promoted (`$0.004` -> `$0.01`), over-half-cent dropped (`$0.006` -> `$0.00`), remainder ties broken by `Symbol` ASC, `poolCents == 0`, strict `sum(BUY) == sum(SELL)` invariant.
  - Deterministic ordering (`SELL` before `BUY`, `Symbol` ASC).
  - Purity checks confirming input slices and `Stock` values are unchanged.
  - `Stock.CurrentPrice` positive, zero, and negative cases.
  - Decimal-only inputs (strings/ints; zero `float32`/`float64`).

## Verification Plan

### Automated Tests
Run in `D:\PROYECTOS\FINTUAL\portfolio-zero-floats-given`:
1. `go vet ./...`
2. Regex check confirming zero `\bfloat(32|64)\b` matches in `*.go` (`Select-String -Path *.go -Pattern '\bfloat(32|64)\b'`).
3. `go test -v -race ./...` (falling back to `go test -v ./...` and reporting exact `-race` output if cgo/C compiler is unavailable).

### Manual Verification
- Confirm `go.mod` contains only `github.com/shopspring/decimal`.
- Confirm only `portfolio.go` and `portfolio_test.go` are added (no unused helpers, configs, or extra packages).
