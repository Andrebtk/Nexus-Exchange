package services

import "fmt"

// Money is stored and calculated as int64 cents everywhere: in Go, in
// Postgres (BIGINT) and in the API. Floating point never touches a balance.

// StartingBalanceCents is the simulated cash every new account starts with ($1,000).
const StartingBalanceCents int64 = 100_000

// FormatCents renders cents as dollars for messages, e.g. 123456 -> "$1234.56".
func FormatCents(c int64) string {
	sign := ""
	if c < 0 {
		sign, c = "-", -c
	}
	return fmt.Sprintf("%s$%d.%02d", sign, c/100, c%100)
}
