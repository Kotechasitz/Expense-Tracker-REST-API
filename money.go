package main

import (
	"bytes"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
)

// Satang is an amount of money in satang (1 baht = 100 satang).
// Storing whole satang as an integer avoids float rounding errors.
// In JSON it is written and read as baht with up to 2 decimals, e.g. 150.25.
type Satang int64

// amountError marks a bad amount so the handler can show its message to the client.
type amountError struct{ msg string }

func (e *amountError) Error() string { return e.msg }

// MarshalJSON writes the amount as a JSON number in baht, e.g. 15025 -> 150.25.
func (s Satang) MarshalJSON() ([]byte, error) {
	n := int64(s)
	sign := ""
	if n < 0 {
		sign = "-"
		n = -n
	}
	return []byte(fmt.Sprintf("%s%d.%02d", sign, n/100, n%100)), nil
}

// UnmarshalJSON reads a JSON number in baht. It parses the number's text
// directly, never through float64, so 150.25 becomes exactly 15025.
func (s *Satang) UnmarshalJSON(data []byte) error {
	if bytes.Equal(data, []byte("null")) {
		return &amountError{"amount is required"}
	}
	if len(data) > 0 && data[0] == '"' {
		return &amountError{"amount must be a number, not a string"}
	}
	v, err := parseBaht(string(data))
	if err != nil {
		return err
	}
	*s = v
	return nil
}

func parseBaht(text string) (Satang, error) {
	bad := &amountError{"amount must be a positive number with at most 2 decimals"}
	if strings.ContainsAny(text, "eE-+") {
		return 0, bad
	}
	whole, frac, _ := strings.Cut(text, ".")
	if len(frac) > 2 {
		return 0, bad
	}
	baht, err := strconv.ParseInt(whole, 10, 64)
	if err != nil || baht > math.MaxInt64/100-1 {
		return 0, bad
	}
	// "150.2" means 20 satang, not 2: pad the fraction to 2 digits.
	satang, err := strconv.ParseInt((frac + "00")[:2], 10, 64)
	if err != nil {
		return 0, bad
	}
	total := Satang(baht*100 + satang)
	if total <= 0 {
		return 0, &amountError{"amount must be greater than 0"}
	}
	return total, nil
}

// isAmountError reports whether err came from a bad amount value.
func isAmountError(err error) (string, bool) {
	var ae *amountError
	if errors.As(err, &ae) {
		return ae.msg, true
	}
	return "", false
}
