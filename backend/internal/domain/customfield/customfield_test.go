package customfield

import "testing"

func TestValidateDefinition(t *testing.T) {
	cases := []struct {
		name string
		d    Definition
		ok   bool
	}{
		{"text", Definition{Key: "hobby", Label: "Hobi", Type: Text}, true},
		{"select with options", Definition{Key: "shirt_size", Label: "Ukuran baju", Type: Select, Options: []string{"S", "M", "L"}}, true},
		{"select without options", Definition{Key: "shirt_size", Label: "Ukuran baju", Type: Select}, false},
		{"select with duplicate options", Definition{Key: "size", Label: "Ukuran", Type: Select, Options: []string{"S", "S"}}, false},
		{"bad key", Definition{Key: "Bad Key", Label: "x", Type: Text}, false},
		{"key too short", Definition{Key: "a", Label: "x", Type: Text}, false},
		{"empty label", Definition{Key: "hobby", Label: " ", Type: Text}, false},
		{"unknown type", Definition{Key: "hobby", Label: "Hobi", Type: Type("blob")}, false},
		{"reserved key", Definition{Key: "nik", Label: "NIK", Type: Text}, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if err := ValidateDefinition(c.d); (err == nil) != c.ok {
				t.Errorf("err=%v want ok=%v", err, c.ok)
			}
		})
	}
}

func TestValidateValue(t *testing.T) {
	sel := Definition{Key: "shirt_size", Label: "Ukuran", Type: Select, Options: []string{"S", "M", "L"}}
	cases := []struct {
		name string
		d    Definition
		raw  interface{}
		want interface{}
		ok   bool
	}{
		{"text", Definition{Key: "hobby", Label: "Hobi", Type: Text}, " Membaca ", "Membaca", true},
		{"text too long", Definition{Key: "hobby", Label: "Hobi", Type: Text}, string(make([]byte, 501)), nil, false},
		{"number", Definition{Key: "kids", Label: "Anak", Type: Number}, float64(2), float64(2), true},
		{"number from string", Definition{Key: "kids", Label: "Anak", Type: Number}, "2", nil, false},
		{"date", Definition{Key: "since", Label: "Sejak", Type: Date}, "2026-01-31", "2026-01-31", true},
		{"bad date", Definition{Key: "since", Label: "Sejak", Type: Date}, "31-01-2026", nil, false},
		{"select ok", sel, "M", "M", true},
		{"select not an option", sel, "XL", nil, false},
		{"bool", Definition{Key: "driver", Label: "SIM", Type: Boolean}, true, true, true},
		{"bool wrong type", Definition{Key: "driver", Label: "SIM", Type: Boolean}, "yes", nil, false},
		{"empty is allowed when optional", Definition{Key: "hobby", Label: "Hobi", Type: Text}, "", nil, true},
		{"empty fails when required", Definition{Key: "hobby", Label: "Hobi", Type: Text, Required: true}, "", nil, false},
		{"nil fails when required", Definition{Key: "hobby", Label: "Hobi", Type: Text, Required: true}, nil, nil, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := ValidateValue(c.d, c.raw)
			if (err == nil) != c.ok {
				t.Fatalf("err=%v want ok=%v", err, c.ok)
			}
			if c.ok && got != c.want {
				t.Errorf("got %v want %v", got, c.want)
			}
		})
	}
}
