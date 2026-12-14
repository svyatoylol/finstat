package transaction

import "testing"

func TestMoneyDatabaseConversion(t *testing.T) {
	for _, text := range []string{
		"0.00",
		"-0.01",
		"999999999999.99",
		"92233720368547758.08", // Aggregate above the range of an int64 cent count.
	} {
		t.Run(text, func(t *testing.T) {
			var amount Money
			if err := amount.Scan([]byte(text)); err != nil {
				t.Fatal(err)
			}
			value, err := amount.Value()
			if err != nil || value != text {
				t.Fatalf("database value = %v, %v, want %s", value, err, text)
			}
		})
	}
}
