package portfolio

import (
	"reflect"
	"testing"

	"github.com/shopspring/decimal"
)

func d(s string) decimal.Decimal {
	v, err := decimal.NewFromString(s)
	if err != nil {
		panic("invalid decimal literal in test: " + s + ": " + err.Error())
	}
	return v
}

func assertOrdersEqual(t *testing.T, got, want []Order) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("order count mismatch: got %d (%+v), want %d (%+v)", len(got), got, len(want), want)
	}
	for i := range want {
		g, w := got[i], want[i]
		if g.Symbol != w.Symbol || g.Action != w.Action || !g.Amount.Equal(w.Amount) || !g.Shares.Equal(w.Shares) {
			t.Errorf("order[%d] mismatch:\n  got:  {Symbol:%q Action:%q Amount:%s Shares:%s}\n  want: {Symbol:%q Action:%q Amount:%s Shares:%s}",
				i, g.Symbol, g.Action, g.Amount.StringFixed(2), g.Shares, w.Symbol, w.Action, w.Amount.StringFixed(2), w.Shares)
		}
		if g.Amount.Exponent() != -2 {
			t.Errorf("order[%d] (%s) Amount exponent = %d, want -2", i, g.Symbol, g.Amount.Exponent())
		}
	}
}

func TestStockCurrentPrice(t *testing.T) {
	orig := Stock{Symbol: "XYZ", Price: d("100.00")}

	got, err := orig.CurrentPrice(d("123.45"))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !got.Equal(d("123.45")) {
		t.Fatalf("got %s, want 123.45", got)
	}
	if !orig.Price.Equal(d("100.00")) {
		t.Fatalf("CurrentPrice mutated receiver: got %s, want 100.00", orig.Price)
	}

	for _, bad := range []string{"0", "-0.01", "-100"} {
		price, err := orig.CurrentPrice(d(bad))
		if err == nil {
			t.Errorf("CurrentPrice(%s): expected error, got nil", bad)
		}
		if !price.IsZero() {
			t.Errorf("CurrentPrice(%s): expected zero decimal on error, got %s", bad, price)
		}
	}
}

func TestRebalanceIllustrativeExample(t *testing.T) {
	p := Portfolio{
		Holdings: []Holding{
			{Stock: Stock{Symbol: "META", Price: d("100.00")}, Shares: d("10")},
			{Stock: Stock{Symbol: "APPL", Price: d("200.00")}, Shares: d("5")},
		},
		Allocations: []Allocation{
			{Stock: Stock{Symbol: "META", Price: d("100.00")}, Weight: d("0.4")},
			{Stock: Stock{Symbol: "APPL", Price: d("200.00")}, Weight: d("0.6")},
		},
	}

	got, err := p.Rebalance()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := []Order{
		{Symbol: "META", Action: ActionSell, Amount: d("200.00"), Shares: d("2")},
		{Symbol: "APPL", Action: ActionBuy, Amount: d("200.00"), Shares: d("1")},
	}
	assertOrdersEqual(t, got, want)
}

func TestRebalanceEmptyAndZeroValue(t *testing.T) {
	tests := []struct {
		name      string
		portfolio Portfolio
	}{
		{
			name:      "both nil",
			portfolio: Portfolio{},
		},
		{
			name:      "both empty slices",
			portfolio: Portfolio{Holdings: []Holding{}, Allocations: []Allocation{}},
		},
		{
			name: "empty holdings with valid allocations",
			portfolio: Portfolio{
				Allocations: []Allocation{
					{Stock: Stock{Symbol: "AAA", Price: d("50")}, Weight: d("0.6")},
					{Stock: Stock{Symbol: "BBB", Price: d("25")}, Weight: d("0.4")},
				},
			},
		},
		{
			name: "all zero-share holdings with valid allocations",
			portfolio: Portfolio{
				Holdings: []Holding{
					{Stock: Stock{Symbol: "AAA", Price: d("50")}, Shares: d("0")},
				},
				Allocations: []Allocation{
					{Stock: Stock{Symbol: "AAA", Price: d("50")}, Weight: d("1")},
				},
			},
		},
		{
			name: "already balanced portfolio",
			portfolio: Portfolio{
				Holdings: []Holding{
					{Stock: Stock{Symbol: "AAA", Price: d("100")}, Shares: d("4")},
					{Stock: Stock{Symbol: "BBB", Price: d("200")}, Shares: d("3")},
				},
				Allocations: []Allocation{
					{Stock: Stock{Symbol: "AAA", Price: d("100")}, Weight: d("0.4")},
					{Stock: Stock{Symbol: "BBB", Price: d("200")}, Weight: d("0.6")},
				},
			},
		},
		{
			name: "explicit zero weight for unheld asset with balanced portfolio",
			portfolio: Portfolio{
				Holdings: []Holding{
					{Stock: Stock{Symbol: "AAA", Price: d("100")}, Shares: d("1")},
				},
				Allocations: []Allocation{
					{Stock: Stock{Symbol: "AAA", Price: d("100")}, Weight: d("1")},
					{Stock: Stock{Symbol: "BBB", Price: d("50")}, Weight: d("0")},
				},
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := tc.portfolio.Rebalance()
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got == nil {
				t.Fatalf("expected non-nil empty slice, got nil")
			}
			if len(got) != 0 {
				t.Fatalf("expected 0 orders, got %+v", got)
			}
		})
	}
}

func TestRebalanceValidationErrors(t *testing.T) {
	tests := []struct {
		name      string
		portfolio Portfolio
	}{
		{
			name: "empty holdings with invalid allocation sum",
			portfolio: Portfolio{
				Allocations: []Allocation{
					{Stock: Stock{Symbol: "AAA", Price: d("10")}, Weight: d("0.5")},
				},
			},
		},
		{
			name: "non-empty holdings with empty allocations",
			portfolio: Portfolio{
				Holdings: []Holding{
					{Stock: Stock{Symbol: "AAA", Price: d("10")}, Shares: d("5")},
				},
			},
		},
		{
			name: "zero-share holding with non-positive price",
			portfolio: Portfolio{
				Holdings: []Holding{
					{Stock: Stock{Symbol: "AAA", Price: d("0")}, Shares: d("0")},
				},
				Allocations: []Allocation{
					{Stock: Stock{Symbol: "BBB", Price: d("10")}, Weight: d("1")},
				},
			},
		},
		{
			name: "zero-share holding with blank symbol",
			portfolio: Portfolio{
				Holdings: []Holding{
					{Stock: Stock{Symbol: "   ", Price: d("10")}, Shares: d("0")},
				},
				Allocations: []Allocation{
					{Stock: Stock{Symbol: "BBB", Price: d("10")}, Weight: d("1")},
				},
			},
		},
		{
			name: "zero-weight allocation with negative price",
			portfolio: Portfolio{
				Allocations: []Allocation{
					{Stock: Stock{Symbol: "AAA", Price: d("10")}, Weight: d("1")},
					{Stock: Stock{Symbol: "BBB", Price: d("-1")}, Weight: d("0")},
				},
			},
		},
		{
			name: "zero-weight allocation with blank symbol",
			portfolio: Portfolio{
				Allocations: []Allocation{
					{Stock: Stock{Symbol: "AAA", Price: d("10")}, Weight: d("1")},
					{Stock: Stock{Symbol: "\t ", Price: d("10")}, Weight: d("0")},
				},
			},
		},
		{
			name: "negative shares",
			portfolio: Portfolio{
				Holdings: []Holding{
					{Stock: Stock{Symbol: "AAA", Price: d("10")}, Shares: d("-1")},
				},
				Allocations: []Allocation{
					{Stock: Stock{Symbol: "AAA", Price: d("10")}, Weight: d("1")},
				},
			},
		},
		{
			name: "negative weight",
			portfolio: Portfolio{
				Allocations: []Allocation{
					{Stock: Stock{Symbol: "AAA", Price: d("10")}, Weight: d("1.2")},
					{Stock: Stock{Symbol: "BBB", Price: d("10")}, Weight: d("-0.2")},
				},
			},
		},
		{
			name: "duplicate normalized allocations",
			portfolio: Portfolio{
				Allocations: []Allocation{
					{Stock: Stock{Symbol: "aapl", Price: d("150")}, Weight: d("0.5")},
					{Stock: Stock{Symbol: " AAPL ", Price: d("150")}, Weight: d("0.5")},
				},
			},
		},
		{
			name: "conflicting prices across duplicate holdings",
			portfolio: Portfolio{
				Holdings: []Holding{
					{Stock: Stock{Symbol: "AAA", Price: d("100")}, Shares: d("1")},
					{Stock: Stock{Symbol: "aaa", Price: d("100.01")}, Shares: d("2")},
				},
				Allocations: []Allocation{
					{Stock: Stock{Symbol: "AAA", Price: d("100")}, Weight: d("1")},
				},
			},
		},
		{
			name: "conflicting price between holding and allocation",
			portfolio: Portfolio{
				Holdings: []Holding{
					{Stock: Stock{Symbol: "AAA", Price: d("100")}, Shares: d("1")},
				},
				Allocations: []Allocation{
					{Stock: Stock{Symbol: "AAA", Price: d("100.01")}, Weight: d("1")},
				},
			},
		},
		{
			name: "weight sum slightly below 1",
			portfolio: Portfolio{
				Holdings: []Holding{
					{Stock: Stock{Symbol: "AAA", Price: d("100")}, Shares: d("1")},
				},
				Allocations: []Allocation{
					{Stock: Stock{Symbol: "AAA", Price: d("100")}, Weight: d("0.9999")},
				},
			},
		},
		{
			name: "weight sum slightly above 1",
			portfolio: Portfolio{
				Holdings: []Holding{
					{Stock: Stock{Symbol: "AAA", Price: d("100")}, Shares: d("1")},
				},
				Allocations: []Allocation{
					{Stock: Stock{Symbol: "AAA", Price: d("100")}, Weight: d("1.0001")},
				},
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := tc.portfolio.Rebalance()
			if err == nil {
				t.Fatalf("expected error, got nil (orders: %+v)", got)
			}
			if got != nil {
				t.Fatalf("expected nil orders on error, got %+v", got)
			}
		})
	}
}

func TestRebalanceDuplicateHoldingsAndScaleEqualPrices(t *testing.T) {
	p := Portfolio{
		Holdings: []Holding{
			{Stock: Stock{Symbol: "meta", Price: d("100.0")}, Shares: d("4")},
			{Stock: Stock{Symbol: " META ", Price: d("100.00")}, Shares: d("6")},
		},
		Allocations: []Allocation{
			{Stock: Stock{Symbol: "Meta", Price: d("100")}, Weight: d("0.5")},
			{Stock: Stock{Symbol: "nvda", Price: d("50.00")}, Weight: d("0.5")},
		},
	}

	got, err := p.Rebalance()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := []Order{
		{Symbol: "META", Action: ActionSell, Amount: d("500.00"), Shares: d("5")},
		{Symbol: "NVDA", Action: ActionBuy, Amount: d("500.00"), Shares: d("10")},
	}
	assertOrdersEqual(t, got, want)
}

func TestRebalanceFullExitsExactShares(t *testing.T) {
	p := Portfolio{
		Holdings: []Holding{
			// Unallocated holding with repeating decimal price ratio.
			{Stock: Stock{Symbol: "OLD1", Price: d("3.00")}, Shares: d("1.11111111")},
			// Explicit zero-weight holding.
			{Stock: Stock{Symbol: "OLD2", Price: d("7.00")}, Shares: d("2.33333333")},
			{Stock: Stock{Symbol: "KEEP", Price: d("10.00")}, Shares: d("10")},
		},
		Allocations: []Allocation{
			{Stock: Stock{Symbol: "OLD2", Price: d("7.00")}, Weight: d("0")},
			{Stock: Stock{Symbol: "KEEP", Price: d("10.00")}, Weight: d("1")},
		},
	}

	got, err := p.Rebalance()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// Exact deltas: OLD1 = 3.33333333, OLD2 = 16.33333331, sum = 19.66666664 -> poolCents = 1967.
	// Remainders: OLD1 = 0.33333333, OLD2 = 0.33333331 -> OLD1 wins the +1 cent.
	want := []Order{
		{Symbol: "OLD1", Action: ActionSell, Amount: d("3.34"), Shares: d("1.11111111")},
		{Symbol: "OLD2", Action: ActionSell, Amount: d("16.33"), Shares: d("2.33333333")},
		{Symbol: "KEEP", Action: ActionBuy, Amount: d("19.67"), Shares: d("1.967")},
	}
	assertOrdersEqual(t, got, want)
}

func TestRebalanceHamiltonEdgeCases(t *testing.T) {
	t.Run("dust below half cent per side yields empty orders", func(t *testing.T) {
		p := Portfolio{
			Holdings: []Holding{
				{Stock: Stock{Symbol: "AAA", Price: d("1")}, Shares: d("1.004")},
				{Stock: Stock{Symbol: "BBB", Price: d("1")}, Shares: d("0.996")},
			},
			Allocations: []Allocation{
				{Stock: Stock{Symbol: "AAA", Price: d("1")}, Weight: d("0.5")},
				{Stock: Stock{Symbol: "BBB", Price: d("1")}, Weight: d("0.5")},
			},
		}
		got, err := p.Rebalance()
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(got) != 0 {
			t.Fatalf("expected 0 orders, got %+v", got)
		}
	})

	t.Run("sub-half-cent promoted up and tie broken by symbol", func(t *testing.T) {
		// Total = 100.00.
		// Buys:  BBB +0.004, AAA +0.004 (M = 0.008, poolCents = 1). AAA wins tie.
		// Sells: CCC -0.006, DDD -0.002 (M = 0.008, poolCents = 1). CCC wins.
		p := Portfolio{
			Holdings: []Holding{
				{Stock: Stock{Symbol: "BBB", Price: d("1")}, Shares: d("24.996")},
				{Stock: Stock{Symbol: "AAA", Price: d("1")}, Shares: d("24.996")},
				{Stock: Stock{Symbol: "CCC", Price: d("1")}, Shares: d("25.006")},
				{Stock: Stock{Symbol: "DDD", Price: d("1")}, Shares: d("25.002")},
			},
			Allocations: []Allocation{
				{Stock: Stock{Symbol: "AAA", Price: d("1")}, Weight: d("0.25")},
				{Stock: Stock{Symbol: "BBB", Price: d("1")}, Weight: d("0.25")},
				{Stock: Stock{Symbol: "CCC", Price: d("1")}, Weight: d("0.25")},
				{Stock: Stock{Symbol: "DDD", Price: d("1")}, Weight: d("0.25")},
			},
		}
		got, err := p.Rebalance()
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		want := []Order{
			{Symbol: "CCC", Action: ActionSell, Amount: d("0.01"), Shares: d("0.01")},
			{Symbol: "AAA", Action: ActionBuy, Amount: d("0.01"), Shares: d("0.01")},
		}
		assertOrdersEqual(t, got, want)
	})

	t.Run("over-half-cent dropped down", func(t *testing.T) {
		// Total = 100.00.
		// Sells: ZZZ -0.006, MMM -0.006 (M = 0.012, poolCents = 1).
		// Equal remainders 0.6 -> MMM wins tie, ZZZ drops to $0.00 and is omitted.
		p := Portfolio{
			Holdings: []Holding{
				{Stock: Stock{Symbol: "ZZZ", Price: d("1")}, Shares: d("25.006")},
				{Stock: Stock{Symbol: "MMM", Price: d("1")}, Shares: d("25.006")},
				{Stock: Stock{Symbol: "BUY", Price: d("1")}, Shares: d("49.988")},
			},
			Allocations: []Allocation{
				{Stock: Stock{Symbol: "ZZZ", Price: d("1")}, Weight: d("0.25")},
				{Stock: Stock{Symbol: "MMM", Price: d("1")}, Weight: d("0.25")},
				{Stock: Stock{Symbol: "BUY", Price: d("1")}, Weight: d("0.50")},
			},
		}
		got, err := p.Rebalance()
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		want := []Order{
			{Symbol: "MMM", Action: ActionSell, Amount: d("0.01"), Shares: d("0.01")},
			{Symbol: "BUY", Action: ActionBuy, Amount: d("0.01"), Shares: d("0.01")},
		}
		assertOrdersEqual(t, got, want)
	})

	t.Run("full-exit dust promoted to one cent keeps exact shares", func(t *testing.T) {
		// Sells: EXIT -0.004 (unallocated, 0.002 shares @ $2), PART -0.004 (partial).
		// poolCents = 1. EXIT < PART alphabetically, so EXIT gets $0.01 with exact shares 0.002.
		p := Portfolio{
			Holdings: []Holding{
				{Stock: Stock{Symbol: "EXIT", Price: d("2")}, Shares: d("0.002")},
				{Stock: Stock{Symbol: "PART", Price: d("1")}, Shares: d("50.004")},
				{Stock: Stock{Symbol: "GROW", Price: d("1")}, Shares: d("49.992")},
			},
			Allocations: []Allocation{
				{Stock: Stock{Symbol: "PART", Price: d("1")}, Weight: d("0.5")},
				{Stock: Stock{Symbol: "GROW", Price: d("1")}, Weight: d("0.5")},
			},
		}
		got, err := p.Rebalance()
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		want := []Order{
			{Symbol: "EXIT", Action: ActionSell, Amount: d("0.01"), Shares: d("0.002")},
			{Symbol: "GROW", Action: ActionBuy, Amount: d("0.01"), Shares: d("0.01")},
		}
		assertOrdersEqual(t, got, want)
	})

	t.Run("full-exit dust rounded down to zero is omitted", func(t *testing.T) {
		// Sells: DUST -0.002 (unallocated), MAIN -0.006.
		// poolCents = 1. MAIN has larger remainder (0.6 > 0.2), so DUST is omitted.
		p := Portfolio{
			Holdings: []Holding{
				{Stock: Stock{Symbol: "DUST", Price: d("1")}, Shares: d("0.002")},
				{Stock: Stock{Symbol: "MAIN", Price: d("1")}, Shares: d("50.006")},
				{Stock: Stock{Symbol: "GROW", Price: d("1")}, Shares: d("49.992")},
			},
			Allocations: []Allocation{
				{Stock: Stock{Symbol: "MAIN", Price: d("1")}, Weight: d("0.5")},
				{Stock: Stock{Symbol: "GROW", Price: d("1")}, Weight: d("0.5")},
			},
		}
		got, err := p.Rebalance()
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		want := []Order{
			{Symbol: "MAIN", Action: ActionSell, Amount: d("0.01"), Shares: d("0.01")},
			{Symbol: "GROW", Action: ActionBuy, Amount: d("0.01"), Shares: d("0.01")},
		}
		assertOrdersEqual(t, got, want)
	})
}

func TestRebalanceWeightedThreeWaySplit(t *testing.T) {
	// Total = $100.01 split across 0.333 / 0.333 / 0.334:
	//   AAA target = 33.30333 (base 3330, rem 0.333)
	//   BBB target = 33.30333 (base 3330, rem 0.333)
	//   CCC target = 33.40334 (base 3340, rem 0.334)
	// poolCents = 10001, baseSum = 10000, remaining = 1 -> CCC wins +1 cent.
	p := Portfolio{
		Holdings: []Holding{
			{Stock: Stock{Symbol: "SRC", Price: d("100.01")}, Shares: d("1")},
		},
		Allocations: []Allocation{
			{Stock: Stock{Symbol: "AAA", Price: d("10.00")}, Weight: d("0.333")},
			{Stock: Stock{Symbol: "BBB", Price: d("10.00")}, Weight: d("0.333")},
			{Stock: Stock{Symbol: "CCC", Price: d("10.00")}, Weight: d("0.334")},
		},
	}

	got, err := p.Rebalance()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := []Order{
		{Symbol: "SRC", Action: ActionSell, Amount: d("100.01"), Shares: d("1")},
		{Symbol: "AAA", Action: ActionBuy, Amount: d("33.30"), Shares: d("3.33")},
		{Symbol: "BBB", Action: ActionBuy, Amount: d("33.30"), Shares: d("3.33")},
		{Symbol: "CCC", Action: ActionBuy, Amount: d("33.41"), Shares: d("3.341")},
	}
	assertOrdersEqual(t, got, want)
}

func TestRebalanceExtremeRemainingEqualsLen(t *testing.T) {
	// Two $1.008 sells sum to M = $2.016 -> poolCents = round(201.6) = 202.
	// baseCents = [100, 100], baseSum = 200, so remaining = 2 == len(sells).
	// Both sells must receive +1 cent without out-of-bounds or overflow.
	p := Portfolio{
		Holdings: []Holding{
			{Stock: Stock{Symbol: "S2", Price: d("1.008")}, Shares: d("1")},
			{Stock: Stock{Symbol: "S1", Price: d("1.008")}, Shares: d("1")},
		},
		Allocations: []Allocation{
			{Stock: Stock{Symbol: "B1", Price: d("1.00")}, Weight: d("1")},
		},
	}

	got, err := p.Rebalance()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := []Order{
		{Symbol: "S1", Action: ActionSell, Amount: d("1.01"), Shares: d("1")},
		{Symbol: "S2", Action: ActionSell, Amount: d("1.01"), Shares: d("1")},
		{Symbol: "B1", Action: ActionBuy, Amount: d("2.02"), Shares: d("2.02")},
	}
	assertOrdersEqual(t, got, want)
}

func TestRebalanceSkewedMultiAssetInvariants(t *testing.T) {
	p := Portfolio{
		Holdings: []Holding{
			{Stock: Stock{Symbol: " wht ", Price: d("317.43")}, Shares: d("12.3456")},
			{Stock: Stock{Symbol: "alp", Price: d("17.89")}, Shares: d("0.75")},
			{Stock: Stock{Symbol: "mid", Price: d("88.12")}, Shares: d("4.5")},
			{Stock: Stock{Symbol: "ext", Price: d("42.07")}, Shares: d("3.125")},
			{Stock: Stock{Symbol: "zro", Price: d("19.99")}, Shares: d("2.25")},
		},
		Allocations: []Allocation{
			{Stock: Stock{Symbol: "ALP", Price: d("17.89")}, Weight: d("0.4713")},
			{Stock: Stock{Symbol: "NEW1", Price: d("523.11")}, Weight: d("0.2117")},
			{Stock: Stock{Symbol: "NEW2", Price: d("0.37")}, Weight: d("0.1931")},
			{Stock: Stock{Symbol: "MID", Price: d("88.12")}, Weight: d("0.0889")},
			{Stock: Stock{Symbol: "WHT", Price: d("317.43")}, Weight: d("0.035")},
			{Stock: Stock{Symbol: "ZRO", Price: d("19.99")}, Weight: d("0")},
		},
	}

	orders, err := p.Rebalance()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(orders) == 0 {
		t.Fatal("expected non-empty orders")
	}

	// Independently compute exact unrounded deltas.
	values := map[string]decimal.Decimal{
		"WHT":  d("317.43").Mul(d("12.3456")),
		"ALP":  d("17.89").Mul(d("0.75")),
		"MID":  d("88.12").Mul(d("4.5")),
		"EXT":  d("42.07").Mul(d("3.125")),
		"ZRO":  d("19.99").Mul(d("2.25")),
		"NEW1": decimal.Zero,
		"NEW2": decimal.Zero,
	}
	weights := map[string]decimal.Decimal{
		"ALP":  d("0.4713"),
		"NEW1": d("0.2117"),
		"NEW2": d("0.1931"),
		"MID":  d("0.0889"),
		"WHT":  d("0.035"),
		"ZRO":  decimal.Zero,
		"EXT":  decimal.Zero,
	}
	total := decimal.Zero
	for _, v := range values {
		total = total.Add(v)
	}
	exactDeltas := make(map[string]decimal.Decimal, len(values))
	for sym, v := range values {
		exactDeltas[sym] = total.Mul(weights[sym]).Sub(v)
	}

	totalBuy := decimal.Zero
	totalSell := decimal.Zero
	seenBuy := false
	var prevSym string
	var prevAction Action
	oneCent := d("0.01")

	for i, o := range orders {
		if !o.Amount.IsPositive() {
			t.Errorf("order[%d] (%s): Amount must be > 0, got %s", i, o.Symbol, o.Amount)
		}
		if o.Amount.Exponent() != -2 {
			t.Errorf("order[%d] (%s): Amount exponent must be -2, got %d", i, o.Symbol, o.Amount.Exponent())
		}
		if !o.Shares.IsPositive() {
			t.Errorf("order[%d] (%s): Shares must be > 0, got %s", i, o.Symbol, o.Shares)
		}

		exact := exactDeltas[o.Symbol]
		switch o.Action {
		case ActionSell:
			if seenBuy {
				t.Errorf("order[%d] (%s): SELL appeared after BUY", i, o.Symbol)
			}
			if !exact.IsNegative() {
				t.Errorf("order[%d] (%s): sign flip — SELL emitted for exact delta %s", i, o.Symbol, exact)
			}
			if diff := o.Amount.Sub(exact.Neg()).Abs(); !diff.LessThan(oneCent) {
				t.Errorf("order[%d] (%s): rounding error %s >= $0.01", i, o.Symbol, diff)
			}
			totalSell = totalSell.Add(o.Amount)
		case ActionBuy:
			seenBuy = true
			if !exact.IsPositive() {
				t.Errorf("order[%d] (%s): sign flip — BUY emitted for exact delta %s", i, o.Symbol, exact)
			}
			if diff := o.Amount.Sub(exact).Abs(); !diff.LessThan(oneCent) {
				t.Errorf("order[%d] (%s): rounding error %s >= $0.01", i, o.Symbol, diff)
			}
			totalBuy = totalBuy.Add(o.Amount)
		default:
			t.Fatalf("unexpected action %q", o.Action)
		}

		if i > 0 && o.Action == prevAction && o.Symbol <= prevSym {
			t.Errorf("order[%d]: symbols not strictly ascending within %s (%q after %q)", i, o.Action, o.Symbol, prevSym)
		}
		prevSym = o.Symbol
		prevAction = o.Action
	}

	if !totalBuy.Equal(totalSell) {
		t.Fatalf("conservation violated: total_buy=%s != total_sell=%s", totalBuy.StringFixed(2), totalSell.StringFixed(2))
	}
}

func TestRebalancePurityAndDeterministicOrder(t *testing.T) {
	holdings := []Holding{
		{Stock: Stock{Symbol: " zeta ", Price: d("100.00")}, Shares: d("3")},
		{Stock: Stock{Symbol: "beta", Price: d("50.00")}, Shares: d("4")},
		{Stock: Stock{Symbol: "alpha", Price: d("25.00")}, Shares: d("2")},
	}
	allocs := []Allocation{
		{Stock: Stock{Symbol: "gamma", Price: d("10.00")}, Weight: d("0.5")},
		{Stock: Stock{Symbol: "alpha", Price: d("25.00")}, Weight: d("0.5")},
	}

	holdingsCopy := append([]Holding(nil), holdings...)
	allocsCopy := append([]Allocation(nil), allocs...)

	p := Portfolio{Holdings: holdings, Allocations: allocs}
	got, err := p.Rebalance()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if !reflect.DeepEqual(holdings, holdingsCopy) {
		t.Fatalf("Rebalance mutated Holdings slice:\n  got:  %+v\n  want: %+v", holdings, holdingsCopy)
	}
	if !reflect.DeepEqual(allocs, allocsCopy) {
		t.Fatalf("Rebalance mutated Allocations slice:\n  got:  %+v\n  want: %+v", allocs, allocsCopy)
	}

	// Total = 300 + 200 + 50 = 550. Targets: ALPHA 275 (+225), GAMMA 275 (+275).
	// Full exits: BETA (-200, 4 shares), ZETA (-300, 3 shares).
	want := []Order{
		{Symbol: "BETA", Action: ActionSell, Amount: d("200.00"), Shares: d("4")},
		{Symbol: "ZETA", Action: ActionSell, Amount: d("300.00"), Shares: d("3")},
		{Symbol: "ALPHA", Action: ActionBuy, Amount: d("225.00"), Shares: d("9")},
		{Symbol: "GAMMA", Action: ActionBuy, Amount: d("275.00"), Shares: d("27.5")},
	}
	assertOrdersEqual(t, got, want)
}
