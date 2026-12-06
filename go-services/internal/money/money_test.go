package money

import "testing"

func TestDivRound(t *testing.T) {
	tests := []struct {
		name string
		n, d int64
		mode Rounding
		want int64
	}{
		{"half up rounds half away from zero", 25, 10, HalfUp, 3},
		{"half up below half", 24, 10, HalfUp, 2},
		{"half up negative half", -25, 10, HalfUp, -3},
		{"half even rounds half to even down", 25, 10, HalfEven, 2},
		{"half even rounds half to even up", 35, 10, HalfEven, 4},
		{"half even above half", 26, 10, HalfEven, 3},
		{"half even negative half", -25, 10, HalfEven, -2},
		{"exact", 30, 10, HalfEven, 3},
		{"zero", 0, 7, HalfUp, 0},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := DivRound(tc.n, tc.d, tc.mode); got != tc.want {
				t.Fatalf("DivRound(%d, %d) = %d, want %d", tc.n, tc.d, got, tc.want)
			}
		})
	}
}

func TestRate(t *testing.T) {
	tests := []struct {
		rate string
		in   Cents
		mode Rounding
		want Cents
	}{
		{"0.0065", 4_932_150, HalfUp, 32_059},
		{"0.0065", 100, HalfUp, 1},
		{"0.0065", 76_923, HalfUp, 500},
		{"0.015", 150, HalfEven, 2},
		{"0.015", 100, HalfEven, 2},
		{"0.005", 100, HalfEven, 0},
		{"2", 150, HalfUp, 300},
	}
	for _, tc := range tests {
		t.Run(tc.rate, func(t *testing.T) {
			if got := MustRate(tc.rate).Apply(tc.in, tc.mode); got != tc.want {
				t.Fatalf("%s x %d = %d, want %d", tc.rate, tc.in, got, tc.want)
			}
		})
	}
}

func TestParseRateRejectsGarbage(t *testing.T) {
	for _, s := range []string{"", "abc", ".5", "1.2.3"} {
		if _, err := ParseRate(s); err == nil {
			t.Errorf("ParseRate(%q) accepted", s)
		}
	}
}
