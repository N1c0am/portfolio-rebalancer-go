# Portfolio Rebalancer

Single-currency Go stock portfolio rebalancer built with exact arbitrary-precision decimal arithmetic (`github.com/shopspring/decimal`) and zero floating-point math. See [SPEC.md](SPEC.md) for the full API contract, mathematical proof, requirements, and edge-case matrix.

## Design Highlights

- **Zero floats:** All prices, shares, weights, and order amounts use `decimal.Decimal` — `float32` and `float64` are forbidden across production and test code.
- **Exact deltas:** Total value, targets, and deltas use only addition, subtraction, and multiplication (`totalValue = sum(shares * price)`, `delta = totalValue * weight - currentValue`), preserving `sum(deltas) == 0` exactly.
- **Two-Sided Largest Remainder (Hamilton):** The shared flow `M = sum(buyDeltas)` is rounded once to cents (`poolCents`, half away from zero) and distributed independently across buys and sells. This guarantees `sum(BUY Amount) == sum(SELL Amount)` strictly to the cent, adjusts each position by at most `+1` cent, and never flips an order's side.
- **Exact full exits:** Full-exit `SELL` orders (unallocated or explicit `Weight == 0`) emit the exact aggregated held shares rather than `Amount.DivRound(Price, 8)`, avoiding leftover fractional-share dust.
- **Pure and deterministic:** `Stock.CurrentPrice(price)` and `Portfolio.Rebalance()` never mutate receivers or input slices. Orders are emitted with `SELL` before `BUY`, sorted by normalized symbol (`strings.ToUpper(strings.TrimSpace(symbol))`) ascending within each action.
- **No hardcoded tickers:** Any tickers shown in the prompt or examples (including `APPL`) are illustrative only.

## Usage

```go
package main

import (
	"fmt"
	"log"

	"[github.com/shopspring/decimal](https://github.com/shopspring/decimal)"
	"portfolio"
)

func main() {
	mustDec := func(s string) decimal.Decimal {
		v, err := decimal.NewFromString(s)
		if err != nil {
			log.Fatal(err)
		}
		return v
	}

	// Stock.CurrentPrice validates a price without mutating the Stock value.
	meta := portfolio.Stock{Symbol: "META", Price: mustDec("100.00")}
	price, err := meta.CurrentPrice(mustDec("100.00"))
	if err != nil {
		log.Fatal(err)
	}
	meta = portfolio.Stock{Symbol: meta.Symbol, Price: price}

	p := portfolio.Portfolio{
		Holdings: []portfolio.Holding{
			{Stock: meta, Shares: mustDec("10")},
			{Stock: portfolio.Stock{Symbol: "APPL", Price: mustDec("200.00")}, Shares: mustDec("5")},
		},
		Allocations: []portfolio.Allocation{
			{Stock: meta, Weight: mustDec("0.4")},
			{Stock: portfolio.Stock{Symbol: "APPL", Price: mustDec("200.00")}, Weight: mustDec("0.6")},
		},
	}

	orders, err := p.Rebalance()
	if err != nil {
		log.Fatal(err)
	}
	for _, o := range orders {
		fmt.Printf("%s %s $%s (%s shares)\n", o.Action, o.Symbol, o.Amount.StringFixed(2), o.Shares)
	}
}
```

Output (tickers illustrative only):

```text
SELL META $200.00 (2 shares)
BUY APPL $200.00 (1 shares)
```

## Verification

```sh
go vet ./...
go test -v -race ./...
```

Check that no floating-point types appear in any Go file:

```powershell
# PowerShell
Select-String -Path *.go -Pattern '\bfloat(32|64)\b'
```

```sh
# POSIX
grep -En '\bfloat(32|64)\b' *.go
```

> **Note:** `go test -race` requires `CGO_ENABLED=1` and a working C compiler. In environments where cgo is unavailable (`CGO_ENABLED=0` or no C compiler), fall back to `go test -v ./...`.

## LLM Disclosure

This project was developed with assistance from AI tools:

- **Google Gemini** — implementation audit, documentation cleanup, and verification review ([docs/llm-gemini.md](docs/llm-gemini.md)).
- **Google Antigravity** — implementation, tests, documentation, and verification ([docs/llm-antigravity.md](docs/llm-antigravity.md)).