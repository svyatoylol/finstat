package transaction

import (
	"database/sql/driver"
	"errors"
	"fmt"
	"math/big"
	"regexp"
	"strconv"
	"strings"
)

const (
	maxTransactionCents = 99_999_999_999_999 // PostgreSQL NUMERIC(14, 2).
	maxTotalDigits      = 33                 // Enough to sum the full range of BIGINT transaction IDs.
)

var (
	ErrInvalidAmount = errors.New("amount must be between 0.01 and 999999999999.99 with at most two decimal places")
	decimalAmount    = regexp.MustCompile(`^([+-]?)([0-9]*)(?:\.([0-9]*))?(?:[eE]([+-]?[0-9]+))?$`)
)

// Money represents an exact amount as a whole number of minor units.
// The zero value represents 0.00. Arithmetic returns a new Money value.
type Money struct {
	cents big.Int
}

func ParseAmount(text string) (Money, error) {
	amount, err := parseMoney(text)
	if err != nil || !amount.validTransactionAmount() {
		return Money{}, ErrInvalidAmount
	}
	return amount, nil
}

func parseMoney(text string) (Money, error) {
	parts := decimalAmount.FindStringSubmatch(text)
	if parts == nil || (parts[2] == "" && parts[3] == "") {
		return Money{}, ErrInvalidAmount
	}
	digits := strings.TrimLeft(parts[2]+parts[3], "0")
	if digits == "" {
		return Money{}, nil
	}
	var exponent int64
	if parts[4] != "" {
		var err error
		exponent, err = strconv.ParseInt(parts[4], 10, 32)
		if err != nil {
			return Money{}, ErrInvalidAmount
		}
	}

	// Shift the decimal point to express the value in cents.
	shift := exponent - int64(len(parts[3])) + 2
	if shift < 0 {
		end := int64(len(digits)) + shift
		if end <= 0 || strings.Trim(digits[end:], "0") != "" {
			return Money{}, ErrInvalidAmount
		}
		digits = digits[:end]
		shift = 0
	}
	if shift > int64(maxTotalDigits-len(digits)) {
		return Money{}, ErrInvalidAmount
	}

	var result Money
	result.cents.SetString(parts[1]+digits+strings.Repeat("0", int(shift)), 10)
	return result, nil
}

func (m Money) validTransactionAmount() bool {
	return m.cents.Sign() > 0 && m.cents.IsInt64() && m.cents.Int64() <= maxTransactionCents
}

func (m Money) add(other Money) Money {
	var sum Money
	sum.cents.Add(&m.cents, &other.cents)
	return sum
}

func (m Money) sub(other Money) Money {
	var difference Money
	difference.cents.Sub(&m.cents, &other.cents)
	return difference
}

func (m Money) String() string {
	digits, negative := strings.CutPrefix(m.cents.String(), "-")
	sign := ""
	if negative {
		sign = "-"
	}
	if len(digits) < 3 {
		digits = strings.Repeat("0", 3-len(digits)) + digits
	}
	point := len(digits) - 2
	return sign + digits[:point] + "." + digits[point:]
}

func (m Money) MarshalJSON() ([]byte, error) {
	return []byte(m.String()), nil
}

func (m *Money) UnmarshalJSON(data []byte) error {
	amount, err := parseMoney(string(data))
	if err != nil {
		return err
	}
	*m = amount
	return nil
}

func (m Money) Value() (driver.Value, error) {
	return m.String(), nil
}

func (m *Money) Scan(src any) error {
	var text string
	switch value := src.(type) {
	case string:
		text = value
	case []byte:
		text = string(value)
	default:
		return fmt.Errorf("scan money from %T", src)
	}
	amount, err := parseMoney(text)
	if err != nil {
		return err
	}
	*m = amount
	return nil
}
