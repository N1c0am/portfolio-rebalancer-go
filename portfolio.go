// Package portfolio computes balanced, deterministically ordered rebalance
// orders for a single-currency stock portfolio using exact decimal arithmetic.
package portfolio

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/shopspring/decimal"
)

// Action represents the direction of a rebalance order.
type Action string

const (
	ActionBuy  Action = "BUY"
	ActionSell Action = "SELL"
)

// Stock identifies a security and its unit price.
type Stock struct {
	Symbol string
	Price  decimal.Decimal
}

// CurrentPrice validates that price is strictly positive and returns it without
// mutating s. Keeping Stock value-received makes price checks side-effect-free,
// so callers explicitly construct a new Stock when adopting an updated price.
func (s Stock) CurrentPrice(price decimal.Decimal) (decimal.Decimal, error) {
	if !price.IsPositive() {
		return decimal.Zero, fmt.Errorf("price for %q must be positive, got %s", strings.TrimSpace(s.Symbol), price)
	}
	return price, nil
}

// Holding represents a quantity of shares currently owned.
type Holding struct {
	Stock  Stock
	Shares decimal.Decimal
}

// Allocation represents a target portfolio weight in [0, 1].
type Allocation struct {
	Stock  Stock
	Weight decimal.Decimal
}

// Portfolio pairs current holdings with target allocations.
type Portfolio struct {
	Holdings    []Holding
	Allocations []Allocation
}

// Order represents a single buy or sell instruction produced by Rebalance.
type Order struct {
	Symbol string
	Action Action
	Amount decimal.Decimal // Exact 2 decimal places (cents), strictly > 0.
	Shares decimal.Decimal // Exact held shares for full-exit SELL; otherwise Amount.DivRound(Price, 8).
}

type position struct {
	symbol   string
	price    decimal.Decimal
	shares   decimal.Decimal
	weight   decimal.Decimal
	hasAlloc bool
}

type candidate struct {
	pos       *position
	baseCents decimal.Decimal
	remainder decimal.Decimal
	cents     decimal.Decimal
}

const shareScale int32 = 8

var (
	decimalOne = decimal.NewFromInt(1)
)

func normalizeSymbol(raw string) (string, error) {
	sym := strings.ToUpper(strings.TrimSpace(raw))
	if sym == "" {
		return "", errors.New("stock symbol cannot be empty")
	}
	return sym, nil
}

// Rebalance computes a balanced, deterministically ordered set of BUY/SELL
// orders that align p.Holdings with p.Allocations without mutating p.
//
// We use shopspring/decimal exclusively so binary floating-point drift can
// never break conservation or introduce rounding errors in monetary math.
func (p Portfolio) Rebalance() ([]Order, error) {
	if len(p.Holdings) == 0 && len(p.Allocations) == 0 {
		return []Order{}, nil
	}

	positions := make(map[string]*position, len(p.Holdings)+len(p.Allocations))

	// Validate and aggregate holdings by normalized symbol. Even zero-share
	// holdings are validated so invalid symbols or prices fail fast.
	for _, h := range p.Holdings {
		sym, err := normalizeSymbol(h.Stock.Symbol)
		if err != nil {
			return nil, fmt.Errorf("holding: %w", err)
		}
		if !h.Stock.Price.IsPositive() {
			return nil, fmt.Errorf("holding %s: price must be positive, got %s", sym, h.Stock.Price)
		}
		if h.Shares.IsNegative() {
			return nil, fmt.Errorf("holding %s: shares cannot be negative, got %s", sym, h.Shares)
		}

		if pos, ok := positions[sym]; ok {
			if !pos.price.Equal(h.Stock.Price) {
				return nil, fmt.Errorf("holding %s: conflicting prices %s and %s", sym, pos.price, h.Stock.Price)
			}
			pos.shares = pos.shares.Add(h.Shares)
			continue
		}
		positions[sym] = &position{
			symbol: sym,
			price:  h.Stock.Price,
			shares: h.Shares,
		}
	}

	// Validate allocations, reject duplicates, and ensure prices match holdings.
	weightSum := decimal.Zero
	for _, a := range p.Allocations {
		sym, err := normalizeSymbol(a.Stock.Symbol)
		if err != nil {
			return nil, fmt.Errorf("allocation: %w", err)
		}
		if !a.Stock.Price.IsPositive() {
			return nil, fmt.Errorf("allocation %s: price must be positive, got %s", sym, a.Stock.Price)
		}
		if a.Weight.IsNegative() {
			return nil, fmt.Errorf("allocation %s: weight cannot be negative, got %s", sym, a.Weight)
		}

		if pos, ok := positions[sym]; ok {
			if pos.hasAlloc {
				return nil, fmt.Errorf("allocation %s: duplicate symbol", sym)
			}
			if !pos.price.Equal(a.Stock.Price) {
				return nil, fmt.Errorf("allocation %s: conflicting prices %s and %s", sym, pos.price, a.Stock.Price)
			}
			pos.weight = a.Weight
			pos.hasAlloc = true
		} else {
			positions[sym] = &position{
				symbol:   sym,
				price:    a.Stock.Price,
				weight:   a.Weight,
				hasAlloc: true,
			}
		}
		weightSum = weightSum.Add(a.Weight)
	}

	// Requiring exact sum(Weight) == 1 preserves exact zero-sum deltas below.
	if !weightSum.Equal(decimalOne) {
		return nil, fmt.Errorf("allocation weights must sum to 1, got %s", weightSum)
	}

	// Compute total value and deltas using add, sub, and mul only (no division),
	// so sum(delta) == 0 and sum(buyDeltas) == sum(sellMagnitudes) holds exactly.
	totalValue := decimal.Zero
	for _, pos := range positions {
		totalValue = totalValue.Add(pos.shares.Mul(pos.price))
	}
	if totalValue.IsZero() {
		return []Order{}, nil
	}

	var buys, sells []candidate
	buyTotal := decimal.Zero
	for _, pos := range positions {
		currentValue := pos.shares.Mul(pos.price)
		targetValue := totalValue.Mul(pos.weight)
		delta := targetValue.Sub(currentValue)
		if delta.IsZero() {
			continue
		}

		mag := delta
		isBuy := delta.IsPositive()
		if !isBuy {
			mag = delta.Neg()
		}

		scaledCents := mag.Shift(2)
		base := scaledCents.Floor()
		c := candidate{
			pos:       pos,
			baseCents: base,
			remainder: scaledCents.Sub(base),
		}
		if isBuy {
			buyTotal = buyTotal.Add(mag)
			buys = append(buys, c)
		} else {
			sells = append(sells, c)
		}
	}

	// Two-Sided Hamilton rounding: round the shared dollar flow once to cents
	// (half away from zero), then distribute that exact cent pool independently
	// on buys and sells. This guarantees sum(BUY) == sum(SELL) to the cent,
	// bounds every adjustment to 0 or +1 cent, and never flips an order's side.
	poolCents := buyTotal.Shift(2).Round(0)
	if !poolCents.IsPositive() {
		return []Order{}, nil
	}

	allocateHamilton(sells, poolCents)
	allocateHamilton(buys, poolCents)

	orders := make([]Order, 0, len(sells)+len(buys))
	orders = appendOrders(orders, sells, ActionSell)
	orders = appendOrders(orders, buys, ActionBuy)

	// Emit SELL before BUY, ordered by normalized symbol ascending within each action.
	slices.SortFunc(orders, func(a, b Order) int {
		if a.Action != b.Action {
			if a.Action == ActionSell {
				return -1
			}
			return 1
		}
		return cmp.Compare(a.Symbol, b.Symbol)
	})

	return orders, nil
}

// allocateHamilton assigns integer cents summing to poolCents by giving each
// candidate its floor cents, then awarding +1 cent to the candidates with the
// largest exact remainders (breaking ties by normalized symbol ascending).
// Because every remainder is strictly less than 1, remaining is always in
// [0, len(candidates)] — including the boundary case remaining == len(candidates).
func allocateHamilton(candidates []candidate, poolCents decimal.Decimal) {
	baseSum := decimal.Zero
	for i := range candidates {
		baseSum = baseSum.Add(candidates[i].baseCents)
		candidates[i].cents = candidates[i].baseCents
	}

	remaining := int(poolCents.Sub(baseSum).IntPart())

	slices.SortFunc(candidates, func(a, b candidate) int {
		if c := b.remainder.Cmp(a.remainder); c != 0 {
			return c
		}
		return cmp.Compare(a.pos.symbol, b.pos.symbol)
	})

	for i := range remaining {
		candidates[i].cents = candidates[i].cents.Add(decimalOne)
	}
}

func appendOrders(orders []Order, candidates []candidate, action Action) []Order {
	for _, c := range candidates {
		if !c.cents.IsPositive() {
			continue
		}
		// BigInt() rescales integer cents to exp 0 so the resulting Amount always
		// carries exact scale -2 (cents) without int64 overflow risk.
		amount := decimal.NewFromBigInt(c.cents.BigInt(), -2)

		var shares decimal.Decimal
		// Full exits emit exact held shares rather than Amount/Price so no
		// residual fractional-share dust remains on closed positions.
		if action == ActionSell && (!c.pos.hasAlloc || c.pos.weight.IsZero()) {
			shares = c.pos.shares
		} else {
			shares = amount.DivRound(c.pos.price, shareScale)
		}

		orders = append(orders, Order{
			Symbol: c.pos.symbol,
			Action: action,
			Amount: amount,
			Shares: shares,
		})
	}
	return orders
}
