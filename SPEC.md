# Specification — Portfolio Rebalancer

> Personal investments and trading module for rebalancing a single-currency stock portfolio with exact decimal arithmetic.

## 1. Scope & Constraints

- **Language & runtime:** Go (version specified in `go.mod`: `1.27.5`), module `portfolio`.
- **Dependencies:** `github.com/shopspring/decimal` only; no other external dependencies.
- **Zero floats:** `float32` and `float64` are forbidden in production and test code. All monetary values, prices, weights, and share quantities use `decimal.Decimal` (parsed from strings or integers).
- **Minimal layout:** One cohesive `portfolio.go` (plus `portfolio_test.go` when implemented), flat structs, no config objects, no redundant wrapper types, no excessive sentinel errors, no dead code.
- **Purity:** `Stock.CurrentPrice(price)` and `Portfolio.Rebalance()` are pure and must not mutate receivers, slices, structs, or caller-owned `decimal.Decimal` values.
- **No hardcoded tickers:** Any ticker names used in this document or the prompt (including `APPL` in the prompt example `40% META, 60% APPL`) are illustrative only.

---

## 2. Public API

```go
package portfolio

import "github.com/shopspring/decimal"

type Action string

const (
	ActionBuy  Action = "BUY"
	ActionSell Action = "SELL"
)

type Stock struct {
	Symbol string
	Price  decimal.Decimal
}

// CurrentPrice validates that price > 0 and returns it without mutating s.
func (s Stock) CurrentPrice(price decimal.Decimal) (decimal.Decimal, error)

type Holding struct {
	Stock  Stock
	Shares decimal.Decimal
}

type Allocation struct {
	Stock  Stock
	Weight decimal.Decimal
}

type Portfolio struct {
	Holdings    []Holding
	Allocations []Allocation
}

// Rebalance computes a balanced, deterministically ordered set of buy/sell
// orders to align Holdings with Allocations without mutating p.
func (p Portfolio) Rebalance() ([]Order, error)

type Order struct {
	Symbol string
	Action Action
	Amount decimal.Decimal // 2 decimal places (cents), strictly > 0
	Shares decimal.Decimal // Exact held shares for full-exit SELL; otherwise Amount.DivRound(Price, 8)
}
```

### API Notes

- `Stock.CurrentPrice(price)` is a pure validator/accessor: it returns `price, nil` when `price.IsPositive()` and `decimal.Zero, err` when `price <= 0`. Because it is pure, it never modifies `s.Price`; callers construct a new `Stock` value when updating a stock's price.
- `Portfolio.Rebalance()` takes zero arguments and returns `([]Order, error)`. When no orders are needed (empty portfolio, empty holdings with valid allocations, zero total value, already balanced, or `poolCents == 0`), it returns an empty slice `[]Order{}` and `nil` error.

---

## 3. Locked-Down Decisions

| Area | Decision |
| --- | --- |
| Currency & precision | Single currency, rounded to cents (2 decimal places, exact scale `-2`). No currency code or FX conversion. |
| Share precision | Fractional shares computed as `Amount.DivRound(Price, 8)`, except full-exit `SELL` orders which use exact held shares. |
| Symbol normalization | `strings.ToUpper(strings.TrimSpace(symbol))`. Applied everywhere: grouping, conflict checks, tie-breaking, sorting, and `Order.Symbol`. |
| Invalid inputs | Empty/whitespace symbol, `Price <= 0` anywhere (including zero-share holdings and zero-weight allocations), negative `Shares`, negative `Weight`, duplicate normalized `Allocation` symbols, and conflicting prices (`!p1.Equal(p2)`) return `nil, err` with a descriptive error. |
| Price scale equality | Price consistency uses numeric equality (`p1.Equal(p2)`). Differing scales with the same value (e.g., `100.0` vs `100.00`) are valid. |
| Duplicate holdings | Holdings sharing a normalized `Symbol` (with consistent prices) are aggregated by summing `Shares`. |
| Explicit `Weight == 0` | Treated identically to an unallocated holding (target value `0`, full exit if held with positive shares). |
| Weight sum check | Whenever either `Holdings` or `Allocations` is non-empty, `sum(Weight)` must equal exact `1` (`weightSum.Equal(decimal.NewFromInt(1))`). |
| Empty / zero-value cases | Both slices empty, empty `Holdings` with valid `Allocations`, or `totalValue == 0` (after full validation) return `[]Order{}, nil`. |
| Deterministic ordering | All `SELL` orders before all `BUY` orders; within each action, sorted by normalized `Symbol` ASC. |

---

## 4. Mathematical Specification

### 4.1 Exact Deltas (No Division)

For each unique normalized symbol $i$ present in aggregated `Holdings` and/or `Allocations`:

- $P_i$: validated price ($P_i > 0$).
- $S_i$: aggregated held shares ($S_i \ge 0$; `0` if absent from `Holdings`).
- $W_i$: target weight ($W_i \ge 0$; `0` if absent from `Allocations`).
- Current value: $V_i = S_i \times P_i$
- Total value: $T = \sum_i V_i$
- Target value: $G_i = T \times W_i$
- Exact dollar delta: $D_i = G_i - V_i$

Because only addition, subtraction, and multiplication are used and $\sum_i W_i = 1$:

$$\sum_i D_i = \sum_i T W_i - \sum_i V_i = T \sum_i W_i - T = 0$$

Partition nonzero deltas into two sides (entries with $D_i = 0$ are omitted):

- **Buy side:** $\mathcal{B} = \{ i : D_i > 0 \}$, magnitudes $b_i = D_i > 0$.
- **Sell side:** $\mathcal{S} = \{ i : D_i < 0 \}$, magnitudes $s_i = -D_i > 0$.

By conservation, $\sum_{i \in \mathcal{B}} b_i = \sum_{j \in \mathcal{S}} s_j = M$.

### 4.2 Two-Sided Largest Remainder (Hamilton) Rounding

Compute the shared integer cent pool:

$$\text{poolCents} = \operatorname{roundHalfAwayFromZero}(M \times 100)$$

(In `shopspring/decimal`, `M.Shift(2).Round(0)` implements half-away-from-zero rounding.)

If $\text{poolCents} = 0$, omit all positions and return `[]Order{}, nil`.

Otherwise, run the identical Hamilton distribution independently on $\mathcal{B}$ (using $b_i$) and on $\mathcal{S}$ (using $s_j$):

1. For each candidate $k$ with exact positive magnitude $m_k$:
   - Scaled cents: $q_k = m_k \times 100$ (exact).
   - Base integer cents: $f_k = \lfloor q_k \rfloor \ge 0$.
   - Exact fractional remainder: $r_k = q_k - f_k \in [0, 1)$.
2. Compute $\text{remaining} = \text{poolCents} - \sum_k f_k$.
   - **Bound guarantee:** Since $\sum f_k \le \sum q_k = 100M$, we have $\sum f_k \le \lfloor 100M \rfloor \le \text{poolCents}$, so $\text{remaining} \ge 0$. Since each $r_k < 1$, $\sum r_k < n$ (where $n$ is the candidate count on that side), so $\text{remaining} \le n$. Every candidate receives either `0` or `+1` cent — never negative (no sign flip) and never `+2` cents.
3. Sort candidates by:
   - Remainder $r_k$ **DESC**, then
   - Normalized `Symbol` **ASC**.
4. Add `+1` cent to the first `remaining` candidates.
5. Convert integer cents to exact 2-decimal-place `Amount`: `decimal.NewFromBigInt(c.cents.BigInt(), -2)`.

**Post-Hamilton invariants:**
- $\sum_{i \in \mathcal{B}} \text{Amount}_i = \sum_{j \in \mathcal{S}} \text{Amount}_j = \text{poolCents} / 100$ strictly to the cent.
- Every candidate keeps its original sign (`BUY` or `SELL`) or rounds to `$0.00`.

### 4.3 Full-Exit & Order Shares Rule

- **Emission rule:** Omit any position whose post-Hamilton `Amount == $0.00`; emit any position with `Amount > $0.00`. Do **not** apply a fixed pre-rounding threshold such as `$0.005`, because Hamilton can push `$0.004` up to `$0.01` or push `$0.006` down to `$0.00`.
- **`Order.Shares` rule:**
  - If `Action == ActionSell` and the position is a full exit (`!hasAlloc || weight.IsZero()`): set `Order.Shares = S_i` (exact aggregated held shares).
  - Otherwise (all `ActionBuy` orders and partial `ActionSell` orders where `hasAlloc && weight.IsPositive()`): set `Order.Shares = Amount.DivRound(Price, 8)`.

### 4.4 Illustrative Examples

**Example A (prompt tickers — illustrative only, no hardcoded symbols):**
- Holdings: `META` 10 @ `$100.00` (`$1000.00`), `APPL` 5 @ `$200.00` (`$1000.00`). Total = `$2000.00`.
- Allocations: `META` `0.4`, `APPL` `0.6`.
- Exact deltas: `META` `-$200.00`, `APPL` `+$200.00`.
- Output:
  1. `{Symbol: "META", Action: ActionSell, Amount: 200.00, Shares: 2}`
  2. `{Symbol: "APPL", Action: ActionBuy, Amount: 200.00, Shares: 1}`

**Example B (Hamilton sub-half-cent promotion & over-half-cent drop):**
- Buy deltas: `AAA` `+$0.004`, `BBB` `+$0.004` ($M = \$0.008$, `poolCents = 1`). Equal remainders `0.4`; tie breaks by `Symbol` ASC so `AAA` gets `$0.01` and `BBB` gets `$0.00` (omitted).
- Sell deltas: `CCC` `-$0.006`, `DDD` `-$0.002` ($M = \$0.008$, `poolCents = 1`). `CCC` gets `$0.01` and `DDD` gets `$0.00` (omitted).
- Balanced output: `SELL CCC $0.01`, `BUY AAA $0.01`.

---

## 5. EARS Requirements (`REQ-1`–`REQ-21`)

- **REQ-1 (Ubiquitous):** The package shall expose `Action` (`ActionBuy = "BUY"`, `ActionSell = "SELL"`), `Stock{Symbol, Price}` with `CurrentPrice(price decimal.Decimal) (decimal.Decimal, error)`, `Holding{Stock, Shares}`, `Allocation{Stock, Weight}`, `Portfolio{Holdings, Allocations}` with `Rebalance() ([]Order, error)`, and `Order{Symbol, Action, Amount, Shares}`.
- **REQ-2 (Ubiquitous):** The system shall perform all financial calculations exclusively with `decimal.Decimal` (no `float32` or `float64` in production or test code) in a single currency rounded to 2 decimal places (cents), with non-full-exit fractional shares rounded to 8 decimal places.
- **REQ-3 (Ubiquitous):** `Stock.CurrentPrice(price)` and `Portfolio.Rebalance()` shall be pure and shall not mutate receivers, input slices, structs, or `decimal.Decimal` values.
- **REQ-4 (Ubiquitous):** The system shall normalize every stock symbol with `strings.ToUpper(strings.TrimSpace(symbol))` for aggregation, deduplication, price-conflict checks, tie-breaking, output sorting, and `Order.Symbol`.
- **REQ-5 (Event-driven):** When `Stock.CurrentPrice(price)` is called with `price > 0`, it shall return `price, nil` without mutating the `Stock` receiver.
- **REQ-6 (Unwanted):** If `Stock.CurrentPrice(price)` is called with `price <= 0`, then it shall return `decimal.Zero` and a descriptive error.
- **REQ-7 (Unwanted):** If any `Holding` or `Allocation` has an empty or whitespace-only symbol after normalization, then `Rebalance()` shall return `nil` and a descriptive error.
- **REQ-8 (Unwanted):** If any `Holding` or `Allocation` has `Price <= 0` (including zero-share holdings and zero-weight allocations), then `Rebalance()` shall return `nil` and a descriptive error.
- **REQ-9 (Unwanted):** If any `Holding` has `Shares < 0` or any `Allocation` has `Weight < 0`, then `Rebalance()` shall return `nil` and a descriptive error.
- **REQ-10 (Unwanted):** If `Allocations` contains two or more entries with the same normalized `Symbol`, then `Rebalance()` shall return `nil` and a descriptive error.
- **REQ-11 (Unwanted):** If two entries (across `Holdings`, across duplicate holdings, or between `Holdings` and `Allocations`) share a normalized `Symbol` with `!p1.Equal(p2)`, then `Rebalance()` shall return `nil` and a descriptive error; numerically equal prices with differing scales (e.g., `100.0` vs `100.00`) shall be accepted.
- **REQ-12 (Event-driven):** When `Holdings` contains multiple entries with the same normalized `Symbol` and consistent prices, `Rebalance()` shall aggregate them by summing their `Shares`.
- **REQ-13 (Unwanted):** If either `Holdings` or `Allocations` is non-empty and the sum of `Allocation.Weight` does not equal exact `1`, then `Rebalance()` shall return `nil` and a descriptive error.
- **REQ-14 (State-driven):** While both `Holdings` and `Allocations` are empty, or `Holdings` is empty with valid `Allocations` (`sum(Weight) == 1`), or total portfolio value equals `0` with otherwise valid inputs, `Rebalance()` shall return an empty `[]Order{}` and `nil` error.
- **REQ-15 (Event-driven):** When computing target deltas, `Rebalance()` shall use exact addition, subtraction, and multiplication only (`totalValue = sum(shares * price)`, `targetValue = totalValue * weight`, `delta = targetValue - currentValue`), ensuring `sum(deltas) == 0`.
- **REQ-16 (Event-driven):** When an `Allocation` explicitly specifies `Weight == 0`, `Rebalance()` shall treat that symbol as a full exit (target value `0`), identical to omitting it from `Allocations`.
- **REQ-17 (Event-driven):** When rounding deltas to cents, `Rebalance()` shall apply Two-Sided Largest Remainder (Hamilton) independently to the buy side and the sell side against the shared `poolCents = roundHalfAwayFromZero(sum(buyDeltas) * 100)`, guaranteeing `sum(BUY Amount) == sum(SELL Amount)` strictly to the cent with no sign flips and at most `+1` cent adjustment per position.
- **REQ-18 (Event-driven):** Within each side of Hamilton distribution, `Rebalance()` shall rank candidates by exact fractional remainder descending and break ties by normalized `Symbol` ascending.
- **REQ-19 (Event-driven):** After Hamilton distribution, `Rebalance()` shall omit every position with `Amount == $0.00` and emit every position with `Amount > $0.00`, without applying any fixed pre-rounding threshold such as `$0.005`.
- **REQ-20 (Event-driven):** When emitting an `Order`, `Rebalance()` shall set `Order.Shares` to exact aggregated held shares for `ActionSell` full exits (`!hasAlloc || weight == 0`), and to `Amount.DivRound(Price, 8)` for all `ActionBuy` orders and partial `ActionSell` orders.
- **REQ-21 (Ubiquitous):** `Rebalance()` shall return orders sorted deterministically with all `SELL` orders before all `BUY` orders, and by normalized `Symbol` ascending within each action.

---

## 6. Edge-Case Matrix

| # | Scenario | Expected Result | REQ |
| --- | --- | --- | --- |
| 1 | `Holdings` and `Allocations` both empty/`nil` | `[]Order{}, nil` | REQ-14 |
| 2 | Empty `Holdings`, valid `Allocations` (`sum(Weight) == 1`) | `[]Order{}, nil` | REQ-14 |
| 3 | Empty `Holdings`, invalid `Allocations` (`sum(Weight) != 1`) | `nil, err` | REQ-13 |
| 4 | Non-empty `Holdings`, empty `Allocations` (`sum(Weight) == 0 != 1`) | `nil, err` | REQ-13 |
| 5 | All holdings have `Shares == 0`, valid `Allocations` (`totalValue == 0`) | `[]Order{}, nil` | REQ-14 |
| 6 | Zero-share holding with `Price <= 0` or blank symbol | `nil, err` | REQ-7, REQ-8 |
| 7 | Zero-weight allocation with `Price <= 0` or blank symbol | `nil, err` | REQ-7, REQ-8 |
| 8 | Negative `Shares` or negative `Weight` | `nil, err` | REQ-9 |
| 9 | Duplicate allocations (`"aapl"` and `" AAPL "`) | `nil, err` | REQ-4, REQ-10 |
| 10 | Duplicate holdings (`"meta"` 4 shares @ `100.0`, `" META "` 6 shares @ `100.00`) | Aggregated to `META` 10 shares @ `100.00` | REQ-4, REQ-11, REQ-12 |
| 11 | Conflicting price across holdings or holding vs allocation (`100` vs `100.01`) | `nil, err` | REQ-11 |
| 12 | Weight sum slightly off (`0.9999` or `1.0001`) | `nil, err` | REQ-13 |
| 13 | Explicit `Weight == 0` for held asset | Full-exit `SELL` with exact held shares (if post-Hamilton `Amount > $0.00`) | REQ-16, REQ-19, REQ-20 |
| 14 | Explicit `Weight == 0` for unheld asset | No order emitted (still validated) | REQ-8, REQ-16 |
| 15 | Unallocated held asset (`!hasAlloc`) | Full-exit `SELL` with exact held shares (if post-Hamilton `Amount > $0.00`) | REQ-19, REQ-20 |
| 16 | Already balanced portfolio (`all deltas == 0`) | `[]Order{}, nil` | REQ-15, REQ-19 |
| 17 | All deltas are sub-half-cent dust summing to `< $0.005` per side | `poolCents == 0`, returns `[]Order{}, nil` | REQ-17, REQ-19 |
| 18 | Sub-half-cent delta pushed UP (`$0.004` + `$0.004` -> `poolCents = 1`) | Alphabetically first symbol emitted at `$0.01`; second omitted | REQ-17, REQ-18, REQ-19 |
| 19 | Over-half-cent delta pushed DOWN (`$0.006` + `$0.006` -> `poolCents = 1`) | Alphabetically first symbol emitted at `$0.01`; second omitted | REQ-17, REQ-18, REQ-19 |
| 20 | Full-exit dust rounds to `$0.00` post-Hamilton | Omitted (no order) | REQ-19 |
| 21 | Full-exit dust promoted to `$0.01` post-Hamilton | Emitted with `Amount: 0.01` and exact `Shares: heldShares` | REQ-19, REQ-20 |
| 22 | Remainder tie between multiple symbols on same side | `+1` cent awarded by normalized `Symbol` ASC | REQ-18 |
| 23 | Multiple `BUY` and `SELL` orders in unsorted mixed-case input | `SELL` before `BUY`, normalized `Symbol` ASC within each; inputs unmutated | REQ-3, REQ-4, REQ-21 |
| 24 | `Stock.CurrentPrice` called with `> 0`, `0`, and `< 0` | Returns `price, nil` for `> 0`; `0, err` for `<= 0`; receiver unmutated | REQ-3, REQ-5, REQ-6 |

---

## 7. Design Trade-offs

| Choice | Alternative Considered | Rationale |
| --- | --- | --- |
| `shopspring/decimal` exclusively | `float64` or custom `int64`/fixed-point | Eliminates binary floating-point rounding drift and keeps arbitrary-precision multiplication exact without overflow. |
| Exact `sum(Weight) == 1` | Tolerance band (e.g., `±0.0001`) | Prevents silently accepting invalid target allocations or skewing `sum(deltas) == 0` exact conservation. |
| Two-Sided Hamilton against shared `poolCents` | Naive per-order rounding or dumping residual onto the largest order | Guarantees `sum(BUY) == sum(SELL)` strictly to the cent, bounds error to `< 1` cent per order, and never flips an order's side. |
| No fixed `$0.005` pre-filter | Drop all `|delta| < $0.005` before rounding | Avoids violating cent conservation when Hamilton promotes `$0.004` to `$0.01` or drops `$0.006` to `$0.00`. |
| Exact `heldShares` on full-exit `SELL` | `Amount.DivRound(Price, 8)` for all orders | Ensures full exits close the exact position with zero leftover fractional share dust. |
| Fractional shares at 8 dp | Whole-share integer lots | Matches modern fractional-share brokerages and preserves precision across high-priced equities. |
| Aggregate duplicate holdings; reject duplicate allocations | Reject both, or overwrite allocations | Users often hold the same ticker across lots/tax-lots, whereas duplicate target weights are ambiguous and almost always a caller bug. |
| Value-receiver pure `Stock.CurrentPrice(price)` | Mutating pointer receiver `(*Stock).CurrentPrice` | Keeps the API side-effect-free and safe to share across calls, matching `AGENTS.md`. |
| Single currency (cents, 2 dp) | Multi-currency + FX rates | Minimal scope matching the take-home prompt without speculative abstraction. |
| Empty slice `[]Order{}` for no-op rebalances | `nil` slice | Satisfies `len(orders) == 0` while serializing cleanly as `[]` rather than `null` if marshaled to JSON. |
