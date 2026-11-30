package sujinpay

import (
	"fmt"
	"math/big"
	"strings"
	"unicode"
)

func parseUSDCents(raw string) (int64, string, error) {
	return parseMajor(raw, 2)
}

func parseMajor(raw string, exponent int) (int64, string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" || exponent < 0 || exponent > 6 {
		return 0, "", fmt.Errorf("amount must be a positive decimal")
	}
	for _, r := range raw {
		if r != '.' && !unicode.IsDigit(r) {
			return 0, "", fmt.Errorf("amount must be a positive decimal")
		}
	}
	whole, frac, ok := strings.Cut(raw, ".")
	if !ok {
		frac = ""
	} else if strings.Contains(frac, ".") {
		return 0, "", fmt.Errorf("amount must be a positive decimal")
	}
	if whole == "" {
		whole = "0"
	}
	if exponent == 0 {
		if strings.Trim(frac, "0") != "" {
			return 0, "", fmt.Errorf("amount must be a whole number of the charge currency")
		}
		frac = ""
	} else if len(frac) > exponent {
		return 0, "", fmt.Errorf("amount has too many decimal places")
	} else {
		for len(frac) < exponent {
			frac += "0"
		}
	}
	w := new(big.Int)
	if _, ok := w.SetString(whole, 10); !ok {
		return 0, "", fmt.Errorf("amount must be a positive decimal")
	}
	minor := new(big.Int).Set(w)
	if exponent > 0 {
		scale := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(exponent)), nil)
		f := new(big.Int)
		if _, ok := f.SetString(frac, 10); !ok {
			return 0, "", fmt.Errorf("amount must be a positive decimal")
		}
		minor = new(big.Int).Add(new(big.Int).Mul(w, scale), f)
	}
	if minor.Sign() <= 0 || !minor.IsInt64() {
		return 0, "", fmt.Errorf("amount must be a positive decimal")
	}
	return minor.Int64(), formatMinor(minor.Int64(), exponent), nil
}

func formatMinor(minor int64, exponent int) string {
	if exponent <= 0 {
		return fmt.Sprintf("%d", minor)
	}
	scale := int64(1)
	for i := 0; i < exponent; i++ {
		scale *= 10
	}
	sign := ""
	if minor < 0 {
		sign = "-"
		minor = -minor
	}
	return fmt.Sprintf("%s%d.%0*d", sign, minor/scale, exponent, minor%scale)
}
