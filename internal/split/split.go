// Package split computes an org profit split. It does not touch game files.
package split

import (
	"fmt"
	"math"
	"math/big"
	"strconv"
	"strings"
)

// TransferFeeRate is the in-game transfer fee charged on top of each send.
// 0.5% is exactly 1/200.
const TransferFeeRate = 0.005

var feeRate = big.NewRat(1, 200)

// Input is one split calculation.
type Input struct {
	Purchases  int64
	Sales      int64
	Unrecorded int64
	// Op is a percent such as "10%" or a flat aUEC amount such as "50000", "50,000", or "50k".
	Op   string
	Ways int
	Fee  bool
}

// Result is the live breakdown shown in the split dialog and CLI.
type Result struct {
	Purchases    int64   `json:"purchases"`
	Sales        int64   `json:"sales"`
	Unrecorded   int64   `json:"unrecorded"`
	AdjustedCost int64   `json:"adjusted_purchases"`
	Profit       int64   `json:"profit"`
	OpAmount     int64   `json:"operational_share"`
	Net          int64   `json:"net"`
	Ways         int     `json:"ways"`
	FeeEnabled   bool    `json:"fee"`
	FeeRate      float64 `json:"fee_rate"`
	ShareExact   float64 `json:"share_exact"`
	PerShare     int64   `json:"per_share"`
	FeePerXfer   int64   `json:"fee_per_transfer"`
	TotalFee     int64   `json:"total_fee"`
	Note         string  `json:"note,omitempty"`
}

// ParseAmount reads a flat aUEC amount. Percent values are rejected.
func ParseAmount(raw string) (int64, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 0, nil
	}
	if strings.Contains(s, "%") {
		return 0, fmt.Errorf("percent is only valid for an operational share, got %q", raw)
	}
	_, value, err := ParseOp(s)
	if err != nil {
		return 0, err
	}
	if value > math.MaxInt64 {
		return 0, fmt.Errorf("amount %q is too large", raw)
	}
	return int64(math.Floor(value)), nil
}

// ParseOp reads an operational share. Empty means zero.
// A trailing % is a percent of profit. Otherwise the value is a flat aUEC amount.
// Commas are ignored. A trailing k multiplies by 1000.
func ParseOp(raw string) (percent bool, value float64, err error) {
	pct, rat, err := parseOpRat(raw)
	if err != nil {
		return false, 0, err
	}
	f, _ := rat.Float64()
	return pct, f, nil
}

func parseOpRat(raw string) (bool, *big.Rat, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return false, new(big.Rat), nil
	}
	s = strings.ReplaceAll(s, ",", "")
	s = strings.ReplaceAll(s, " ", "")
	if strings.HasSuffix(s, "%") {
		n, err := parseFinite(strings.TrimSuffix(s, "%"))
		if err != nil || n.Sign() < 0 {
			return false, nil, fmt.Errorf("invalid operational share %q", raw)
		}
		return true, n, nil
	}
	mult := big.NewRat(1, 1)
	if strings.HasSuffix(strings.ToLower(s), "k") {
		mult = big.NewRat(1000, 1)
		s = s[:len(s)-1]
	}
	n, err := parseFinite(s)
	if err != nil || n.Sign() < 0 {
		return false, nil, fmt.Errorf("invalid operational share %q", raw)
	}
	n.Mul(n, mult)
	f, _ := n.Float64()
	if math.IsInf(f, 0) || math.IsNaN(f) {
		return false, nil, fmt.Errorf("invalid operational share %q", raw)
	}
	return false, n, nil
}

func parseFinite(s string) (*big.Rat, error) {
	if s == "" {
		return nil, fmt.Errorf("empty number")
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
		return nil, fmt.Errorf("invalid number %q", s)
	}
	r, ok := new(big.Rat).SetString(s)
	if !ok {
		return nil, fmt.Errorf("invalid number %q", s)
	}
	return r, nil
}

// Compute returns the split breakdown. Per-share is floored to a whole aUEC and never negative.
// Percent and fee math use exact rationals so values such as 55% of 100 stay whole.
func Compute(in Input) (Result, error) {
	ways := in.Ways
	if ways < 1 {
		ways = 1
	}
	unrecorded := in.Unrecorded
	if unrecorded < 0 {
		unrecorded = 0
	}
	adjusted := in.Purchases + unrecorded
	profit := in.Sales - adjusted
	pct, opVal, err := parseOpRat(in.Op)
	if err != nil {
		return Result{}, err
	}
	opAmount := new(big.Rat).Set(opVal)
	if pct {
		opAmount.Mul(big.NewRat(profit, 1), opVal)
		opAmount.Quo(opAmount, big.NewRat(100, 1))
	}
	if opAmount.Sign() < 0 {
		opAmount.SetInt64(0)
	}
	net := new(big.Rat).Sub(big.NewRat(profit, 1), opAmount)
	if net.Sign() < 0 {
		net.SetInt64(0)
	}
	out := Result{
		Purchases:    in.Purchases,
		Sales:        in.Sales,
		Unrecorded:   unrecorded,
		AdjustedCost: adjusted,
		Profit:       profit,
		OpAmount:     floorRat(opAmount),
		Net:          floorRat(net),
		Ways:         ways,
		FeeEnabled:   in.Fee,
		FeeRate:      TransferFeeRate,
	}
	if profit <= 0 || net.Sign() <= 0 {
		out.Note = "No profit to split."
		return out, nil
	}
	share := new(big.Rat).Quo(net, big.NewRat(int64(ways), 1))
	if in.Fee && ways > 1 {
		// x = net / (1 + (1+fee)*(ways-1)) = net * 200 / (200 + 201*(ways-1))
		denom := big.NewRat(200+201*int64(ways-1), 1)
		share.Mul(net, big.NewRat(200, 1))
		share.Quo(share, denom)
		fee := new(big.Rat).Mul(share, feeRate)
		out.FeePerXfer = floorRat(fee)
		total := new(big.Rat).Mul(fee, big.NewRat(int64(ways-1), 1))
		out.TotalFee = floorRat(total)
	}
	exact, _ := share.Float64()
	out.ShareExact = exact
	out.PerShare = floorRat(share)
	if out.PerShare < 0 {
		out.PerShare = 0
	}
	return out, nil
}

func floorRat(r *big.Rat) int64 {
	if r.Sign() <= 0 {
		return 0
	}
	q := new(big.Int).Quo(r.Num(), r.Denom())
	if !q.IsInt64() {
		return math.MaxInt64
	}
	return q.Int64()
}
