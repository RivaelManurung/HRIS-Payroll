package tax

import "testing"

func TestValidateBrackets(t *testing.T) {
	good := []TaxBracket{
		{Layer: 1, MinTaxableIncome: 0, MaxTaxableIncome: 60000000, Rate: 0.05},
		{Layer: 2, MinTaxableIncome: 60000001, MaxTaxableIncome: 250000000, Rate: 0.15},
		{Layer: 3, MinTaxableIncome: 250000001, MaxTaxableIncome: -1, Rate: 0.25},
	}
	if err := ValidateBrackets(good); err != nil {
		t.Fatalf("good brackets rejected: %v", err)
	}
	mutate := func(f func(b []TaxBracket) []TaxBracket) []TaxBracket {
		c := append([]TaxBracket(nil), good...)
		return f(c)
	}
	bad := map[string][]TaxBracket{
		"empty":        nil,
		"gap":          mutate(func(b []TaxBracket) []TaxBracket { b[1].MinTaxableIncome = 60000005; return b }),
		"overlap":      mutate(func(b []TaxBracket) []TaxBracket { b[1].MinTaxableIncome = 59000000; return b }),
		"not from 0":   mutate(func(b []TaxBracket) []TaxBracket { b[0].MinTaxableIncome = 1; return b }),
		"closed last":  mutate(func(b []TaxBracket) []TaxBracket { b[2].MaxTaxableIncome = 900000000; return b }),
		"rate over 1":  mutate(func(b []TaxBracket) []TaxBracket { b[2].Rate = 1.5; return b }),
		"falling rate": mutate(func(b []TaxBracket) []TaxBracket { b[2].Rate = 0.10; return b }),
		"layer number": mutate(func(b []TaxBracket) []TaxBracket { b[1].Layer = 5; return b }),
	}
	for name, b := range bad {
		if ValidateBrackets(b) == nil {
			t.Errorf("%s must be rejected", name)
		}
	}
}
