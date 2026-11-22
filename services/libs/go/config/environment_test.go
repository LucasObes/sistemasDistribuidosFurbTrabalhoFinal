package config

import "testing"

func TestPositiveInt(t *testing.T) {
	for _, test := range []struct {
		raw     string
		want    int
		invalid bool
	}{
		{"", 2, false}, {"3", 3, false}, {"0", 0, true}, {"-1", 0, true}, {"invalid", 0, true},
	} {
		t.Run(test.raw, func(t *testing.T) {
			got, err := PositiveInt(func(string) string { return test.raw }, "WORKERS", 2)

			if (err != nil) != test.invalid || got != test.want {
				t.Fatalf("got %d, %v", got, err)
			}
		})
	}
}
