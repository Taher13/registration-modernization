// Package money holds amounts as integer cents and makes every rounding decision explicit.
package money

import (
	"fmt"
	"strconv"
	"strings"
)

// Cents is an amount in the smallest unit of a currency.
type Cents int64

// Rounding names how a fractional cent is resolved.
type Rounding int

const (
	// HalfUp rounds halves away from zero (Ruby BigDecimal :half_up).
	HalfUp Rounding = iota + 1
	// HalfEven rounds halves to the nearest even digit (Ruby BigDecimal :banker / :half_even).
	HalfEven
)

// Rate is an exact decimal ratio, for example "0.0065" is 65/10000.
type Rate struct {
	Num int64
	Den int64
}

// MustRate parses a plain decimal string into an exact Rate. It panics on malformed input and
// is meant for package-level rule constants.
func MustRate(s string) Rate {
	r, err := ParseRate(s)
	if err != nil {
		panic(err)
	}
	return r
}

// ParseRate parses a plain decimal string ("0.0065", "1.5", "2") into an exact Rate.
func ParseRate(s string) (Rate, error) {
	whole, frac, _ := strings.Cut(strings.TrimSpace(s), ".")
	digits := whole + frac
	num, err := strconv.ParseInt(digits, 10, 64)
	if err != nil || whole == "" {
		return Rate{}, fmt.Errorf("money: invalid rate %q", s)
	}
	den := int64(1)
	for range frac {
		den *= 10
	}
	return Rate{Num: num, Den: den}, nil
}

// Apply returns c multiplied by the rate, rounded to whole cents with the given mode.
func (r Rate) Apply(c Cents, mode Rounding) Cents {
	return Cents(DivRound(int64(c)*r.Num, r.Den, mode))
}

// DivRound divides n by d (d > 0) and rounds the quotient with the given mode.
func DivRound(n, d int64, mode Rounding) int64 {
	if d <= 0 {
		panic("money: non-positive divisor")
	}
	neg := n < 0
	if neg {
		n = -n
	}
	q, r := n/d, n%d
	switch mode {
	case HalfUp:
		if 2*r >= d {
			q++
		}
	case HalfEven:
		if 2*r > d || (2*r == d && q%2 == 1) {
			q++
		}
	default:
		panic("money: unknown rounding mode")
	}
	if neg {
		return -q
	}
	return q
}

// Sum adds amounts.
func Sum(amounts ...Cents) Cents {
	var t Cents
	for _, a := range amounts {
		t += a
	}
	return t
}
