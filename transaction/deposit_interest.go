package transaction

import "math/big"

const dailyRateDenominator = 365 * 10_000

// Use a fixed 365-day year. Round to the nearest cent, with half cents rounded up.
func compoundDeposit(principal Money, rateBasisPoints, days int64) (Money, error) {
	numerator := int64(dailyRateDenominator) + rateBasisPoints
	lower := roundedDepositBound(&principal.cents, numerator, days, big.ToNegativeInf)
	if lower == nil {
		return Money{}, ErrCapitalRange
	}
	upper := roundedDepositBound(&principal.cents, numerator, days, big.ToPositiveInf)
	if upper == nil || lower.Cmp(upper) != 0 {
		// Finite precision can straddle a rounding boundary at an exact half cent.
		base, divisor := big.NewInt(numerator), big.NewInt(dailyRateDenominator)
		period := big.NewInt(days)
		gcd := new(big.Int).GCD(nil, nil, base, divisor)
		base.Div(base, gcd)
		divisor.Div(divisor, gcd)
		base.Exp(base, period, nil)
		divisor.Exp(divisor, period, nil)
		base.Mul(base, &principal.cents)
		base.Lsh(base, 1)
		base.Add(base, divisor)
		divisor.Lsh(divisor, 1)
		lower.Div(base, divisor)
	}
	if len(lower.String()) > maxTotalDigits {
		return Money{}, ErrCapitalRange
	}
	var result Money
	result.cents.Set(lower)
	return result, nil
}

func roundedDepositBound(principal *big.Int, numerator, days int64, mode big.RoundingMode) *big.Int {
	const precision = 192
	factor := new(big.Float).SetPrec(precision).SetMode(mode).SetInt64(numerator)
	factor.Quo(factor, big.NewFloat(dailyRateDenominator))
	balance := new(big.Float).SetPrec(precision).SetMode(mode).SetInt(principal)
	for days > 0 {
		if days%2 == 1 {
			balance.Mul(balance, factor)
		}
		days /= 2
		if days > 0 {
			factor.Mul(factor, factor)
		}
	}
	if balance.MantExp(nil) > 110 {
		return nil
	}
	balance.Add(balance, big.NewFloat(0.5))
	value, _ := balance.Int(nil)
	return value
}
