package emg

import (
	"errors"
	"math"
	"testing"
)

func repeat(n int, vals ...float64) []float64 {
	var out []float64
	for i := 0; i < n; i++ {
		out = append(out, vals...)
	}
	return out
}

func TestMeanSD(t *testing.T) {
	mu, sd := MeanSD([]float64{2, 4, 4, 4, 5, 5, 7, 9})
	if mu != 5 || sd != 2 {
		t.Fatalf("got %g, %g; want 5, 2", mu, sd)
	}
}

// The original uses the compensated built-in sum: ten times 0.1 is exactly 1.
func TestSumIsCompensated(t *testing.T) {
	if s := Sum(repeat(10, 0.1)); s != 1.0 {
		t.Fatalf("Sum = %.17g, want 1", s)
	}
	if s := Sum([]float64{1e16, 1, -1e16}); s != 1 {
		t.Fatalf("Sum = %g, want 1", s)
	}
}

func TestPercentileNearestRank(t *testing.T) {
	var v []float64
	for i := 100; i >= 1; i-- {
		v = append(v, float64(i))
	}
	if p := Percentile(v, 95); p != 95 {
		t.Fatalf("got %g, want 95", p)
	}
}

func TestCalibrate(t *testing.T) {
	sigmaRest := repeat(50, 0.0, 0.02) // mu 0.01, sigma 0.01: 6 sigma = 0.06
	tinyRest := repeat(50, 0.010, 0.0101)
	tests := []struct {
		name string
		rest []float64
		mvc  float64
		weak bool
	}{
		{"CAL002 fires: span under 6 sigma", sigmaRest, 0.06, true},
		{"CAL001: span over 6 sigma", sigmaRest, 0.08, false},
		{"CAL002 fires: span under 0.02 V", tinyRest, 0.029, true},
		{"CAL001: span over 0.02 V", tinyRest, 0.031, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cal, err := Calibrate(tc.rest, repeat(100, tc.mvc))
			if tc.weak {
				if !errors.Is(err, ErrWeak) || err.Error() != MsgWeak {
					t.Fatalf("want CAL002, got %v", err)
				}
				return
			}
			if err != nil || cal == nil {
				t.Fatalf("want CAL001, got %v", err)
			}
		})
	}
}

func TestCalibrateMVCAndThresholds(t *testing.T) {
	var mvc []float64
	for i := 1; i <= 100; i++ {
		mvc = append(mvc, float64(i)/100)
	}
	cal, err := Calibrate(repeat(10, 0.01), mvc)
	if err != nil || math.Abs(float64(cal.MVC)-0.95) > 1e-12 {
		t.Fatalf("MVC = %v, err %v; want 0.95", cal, err)
	}
	cal, _ = Calibrate(repeat(100, 0.01), repeat(100, 0.11))
	if math.Abs(float64(cal.On)-0.04) > 1e-12 || math.Abs(float64(cal.Off)-0.025) > 1e-12 {
		t.Fatalf("on %v off %v, want 0.04 and 0.025", cal.On, cal.Off)
	}
	if on, off := Thresholds(0, 1); on != 0.30 || off != 0.15 {
		t.Fatalf("Thresholds(0, 1) = %g, %g", on, off)
	}
}

func TestPyFloat(t *testing.T) {
	tests := []struct {
		in   float64
		want string
	}{
		{15, "15.0"},
		{11.079, "11.079"},
		{0.0037818599646796984, "0.0037818599646796984"},
		{0.0001, "0.0001"},
		{0.00001, "1e-05"},
		{1.5e-7, "1.5e-07"},
		{0, "0.0"},
		{-2.5, "-2.5"},
		{1e16, "1e+16"},
	}
	for _, tc := range tests {
		if got := PyFloat(tc.in).String(); got != tc.want {
			t.Errorf("PyFloat(%g) = %s, want %s", tc.in, got, tc.want)
		}
	}
}
