// Package split computes an org profit split. It does not touch game files.
package split

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// TransferFeeRate is the in-game transfer fee charged on top of each send.
const TransferFeeRate = 0.005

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

// ParseOp reads an operational share. Empty means zero.
// A trailing % is a percent of profit. Otherwise the value is a flat aUEC amount.
// Commas are ignored. A trailing k multiplies by 1000.
func ParseOp(raw string) (percent bool, value float64, err error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return false, 0, nil
	}
	s = strings.ReplaceAll(s, ",", "")
	s = strings.ReplaceAll(s, " ", "")
	if strings.HasSuffix(s, "%") {
		n, err := strconv.ParseFloat(strings.TrimSuffix(s, "%"), 64)
		if err != nil || n < 0 {
			return false, 0, fmt.Errorf("invalid operational share %q", raw)
		}
		return true, n, nil
	}
	mult := 1.0
	if strings.HasSuffix(strings.ToLower(s), "k") {
		mult = 1000
		s = s[:len(s)-1]
	}
	n, err := strconv.ParseFloat(s, 64)
	if err != nil || n < 0 {
		return false, 0, fmt.Errorf("invalid operational share %q", raw)
	}
	return false, n * mult, nil
}

// Compute returns the split breakdown. Per-share is floored to a whole aUEC and never negative.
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
	pct, opVal, err := ParseOp(in.Op)
	if err != nil {
		return Result{}, err
	}
	var opAmount float64
	if pct {
		opAmount = (opVal / 100) * float64(profit)
	} else {
		opAmount = opVal
	}
	if opAmount < 0 {
		opAmount = 0
	}
	net := float64(profit) - opAmount
	if net < 0 {
		net = 0
	}
	out := Result{
		Purchases:    in.Purchases,
		Sales:        in.Sales,
		Unrecorded:   unrecorded,
		AdjustedCost: adjusted,
		Profit:       profit,
		OpAmount:     int64(math.Floor(opAmount)),
		Net:          int64(math.Floor(net)),
		Ways:         ways,
		FeeEnabled:   in.Fee,
		FeeRate:      TransferFeeRate,
	}
	if profit <= 0 || net <= 0 {
		out.Note = "No profit to split."
		return out, nil
	}
	share := net / float64(ways)
	if in.Fee && ways > 1 {
		share = net / (1 + (1+TransferFeeRate)*float64(ways-1))
		fee := TransferFeeRate * share
		out.FeePerXfer = int64(math.Floor(fee))
		out.TotalFee = int64(math.Floor(fee * float64(ways-1)))
	}
	out.ShareExact = share
	out.PerShare = int64(math.Floor(share))
	if out.PerShare < 0 {
		out.PerShare = 0
	}
	return out, nil
}
