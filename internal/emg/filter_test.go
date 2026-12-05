package emg

import (
	"math"
	"math/rand"
	"testing"
)

// At f0 = fs/4: w0 = pi/2, cos = 0, sin = 1, alpha = 1 / (2 Q).
func TestDesignCoefficients(t *testing.T) {
	r2 := math.Sqrt2
	a0 := 1 + 1/r2
	tests := []struct {
		kind string
		q    float64
		b, a [3]float64
	}{
		{"lowpass", 1 / r2, [3]float64{0.5 / a0, 1 / a0, 0.5 / a0}, [3]float64{1, 0, (1 - 1/r2) / a0}},
		{"highpass", 1 / r2, [3]float64{0.5 / a0, -1 / a0, 0.5 / a0}, [3]float64{1, 0, (1 - 1/r2) / a0}},
		{"notch", 1, [3]float64{1 / 1.5, 0, 1 / 1.5}, [3]float64{1, 0, 0.5 / 1.5}},
	}
	for _, tc := range tests {
		t.Run(tc.kind, func(t *testing.T) {
			k, err := Design(tc.kind, 250, tc.q, 1000)
			if err != nil {
				t.Fatal(err)
			}
			for i := 0; i < 3; i++ {
				if math.Abs(k.B[i]-tc.b[i]) > 1e-9 || math.Abs(k.A[i]-tc.a[i]) > 1e-9 {
					t.Fatalf("got b=%v a=%v, want b=%v a=%v", k.B, k.A, tc.b, tc.a)
				}
			}
		})
	}
}

func TestDesignUnknownKind(t *testing.T) {
	if _, err := Design("allpass", 10, 1, 1000); err == nil {
		t.Fatal("want an error for an unknown kind")
	}
}

func TestDCGain(t *testing.T) {
	tests := []struct {
		kind string
		f0   float64
		want float64
	}{
		{"lowpass", 6, 1},
		{"highpass", 20, 0},
	}
	for _, tc := range tests {
		t.Run(tc.kind, func(t *testing.T) {
			f := NewBiquad(mustDesign(tc.kind, tc.f0, 0.7071, 1000))
			var y float64
			for i := 0; i < 3000; i++ {
				y = f.Step(1)
			}
			if math.Abs(y-tc.want) > 1e-6 {
				t.Fatalf("step response %.9f, want %.1f", y, tc.want)
			}
		})
	}
}

// Rule 9 of the original: each biquad meets its gain limits at 60 and 50 Hz mains.
func TestFilterChecksPass(t *testing.T) {
	for _, mains := range []int{60, 50} {
		rows := FilterChecks(1000, mains)
		if len(rows) != 3 || len(rows[1].Checks) != 3 {
			t.Fatalf("mains %d: want 3 biquads and 3 notch checks", mains)
		}
		for _, r := range rows {
			for _, c := range r.Checks {
				if !c.OK {
					t.Errorf("mains %d %s at %.0f Hz: %.2f dB vs %.1f", mains, r.Name, c.F, c.Gain, c.Limit)
				}
			}
		}
	}
}

func TestGainMatchesSimulatedSine(t *testing.T) {
	k := mustDesign("lowpass", 6, 0.7071, 1000)
	f := NewBiquad(k)
	peak := 0.0
	for i := 0; i < 4000; i++ {
		y := f.Step(math.Sin(2 * math.Pi * 10 * float64(i) / 1000))
		if i >= 2000 {
			peak = math.Max(peak, math.Abs(y))
		}
	}
	if d := math.Abs(20*math.Log10(peak) - k.GainDB(10, 1000)); d > 0.05 {
		t.Fatalf("simulated and computed gain differ by %.3f dB", d)
	}
}

func feedChain(c *Chain, xs []float64) []float64 {
	out := make([]float64, len(xs))
	for i, x := range xs {
		out[i] = c.Step(Bias + x)
	}
	return out
}

func TestRectifyIsSignSymmetric(t *testing.T) {
	rng := rand.New(rand.NewSource(1))
	xs := make([]float64, 3000)
	neg := make([]float64, 3000)
	for i := range xs {
		xs[i] = rng.NormFloat64() * 0.05
		neg[i] = -xs[i]
	}
	up := feedChain(NewChain(1000, 60, true), xs)
	down := feedChain(NewChain(1000, 60, true), neg)
	for i := range up {
		if math.Abs(up[i]-down[i]) > 1e-12 {
			t.Fatalf("sample %d: %g vs %g", i, up[i], down[i])
		}
		if i >= 1000 && up[i] <= 0 {
			t.Fatalf("sample %d: envelope %g is not positive", i, up[i])
		}
	}
}

func TestEnvelopeOfNoise(t *testing.T) {
	rng := rand.New(rand.NewSource(2))
	sigma := 0.1
	xs := make([]float64, 8000)
	for i := range xs {
		xs[i] = rng.NormFloat64() * sigma
	}
	env := feedChain(NewChain(1000, 60, true), xs)
	mean := Sum(env[2000:]) / 6000
	want := math.Sqrt(2/math.Pi) * sigma
	if math.Abs(mean-want)/want > 0.10 {
		t.Fatalf("mean envelope %.4f, want about %.4f", mean, want)
	}
}

func TestSettlingUnderOneSecond(t *testing.T) {
	xs := make([]float64, 2000)
	for i := range xs {
		xs[i] = 0.5
	}
	env := feedChain(NewChain(1000, 60, true), xs)
	if maxOf(env[:200]) <= 0.01 || maxOf(env[1000:]) >= 0.001 {
		t.Fatalf("step: early max %.4f, late max %.5f", maxOf(env[:200]), maxOf(env[1000:]))
	}
}

func TestHumAndNotch(t *testing.T) {
	tests := []struct {
		name          string
		humHz, mains  int
		notch         bool
		removed       bool
		limitMaxOrMin float64
	}{
		{"50 Hz hum, mains 50", 50, 50, true, true, 0.002},
		{"50 Hz hum, mains 60", 50, 60, true, false, 0.03},
		{"60 Hz hum, mains 60", 60, 60, true, true, 0.002},
		{"60 Hz hum, notch off", 60, 60, false, false, 0.05},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			xs := make([]float64, 4000)
			for i := range xs {
				xs[i] = 0.1 * math.Sin(2*math.Pi*float64(tc.humHz)*float64(i)/1000)
			}
			env := feedChain(NewChain(1000, tc.mains, tc.notch), xs)[2000:]
			if tc.removed && maxOf(env) >= tc.limitMaxOrMin {
				t.Fatalf("hum not removed: max %.4f", maxOf(env))
			}
			if !tc.removed && minOf(env) <= tc.limitMaxOrMin {
				t.Fatalf("hum should pass: min %.4f", minOf(env))
			}
		})
	}
}

func maxOf(v []float64) float64 {
	m := math.Inf(-1)
	for _, x := range v {
		m = math.Max(m, x)
	}
	return m
}

func minOf(v []float64) float64 {
	m := math.Inf(1)
	for _, x := range v {
		m = math.Min(m, x)
	}
	return m
}
