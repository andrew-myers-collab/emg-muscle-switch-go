package emg

import (
	"fmt"
	"math"
)

// Coeffs holds one RBJ biquad, normalized so that A[0] == 1.
type Coeffs struct {
	B, A [3]float64
}

// Design returns the RBJ Audio EQ Cookbook coefficients for kind
// "lowpass", "highpass", "notch", or "bandpass" (0 dB peak).
func Design(kind string, f0, q, fs float64) (Coeffs, error) {
	w0 := 2 * math.Pi * f0 / fs
	c := math.Cos(w0)
	alpha := math.Sin(w0) / (2 * q)
	var b [3]float64
	switch kind {
	case "lowpass":
		b = [3]float64{(1 - c) / 2, 1 - c, (1 - c) / 2}
	case "highpass":
		b = [3]float64{(1 + c) / 2, -(1 + c), (1 + c) / 2}
	case "notch":
		b = [3]float64{1, -2 * c, 1}
	case "bandpass":
		b = [3]float64{alpha, 0, -alpha}
	default:
		return Coeffs{}, fmt.Errorf("unknown biquad kind: %s", kind)
	}
	a := [3]float64{1 + alpha, -2 * c, 1 - alpha}
	var k Coeffs
	for i := range b {
		k.B[i] = b[i] / a[0]
		k.A[i] = a[i] / a[0]
	}
	return k, nil
}

// mustDesign is for the fixed kinds of this package only.
func mustDesign(kind string, f0, q, fs float64) Coeffs {
	k, err := Design(kind, f0, q, fs)
	if err != nil {
		panic(err)
	}
	return k
}

// GainDB returns |H(e^jw)| in dB at frequency f, with a floor of -240 dB.
func (k Coeffs) GainDB(f, fs float64) float64 {
	w := 2 * math.Pi * f / fs
	mag := func(c [3]float64) float64 {
		re := c[0] + c[1]*math.Cos(w) + c[2]*math.Cos(2*w)
		im := c[1]*math.Sin(w) + c[2]*math.Sin(2*w)
		return math.Sqrt(re*re + im*im)
	}
	m := math.Max(mag(k.B)/mag(k.A), 1e-12)
	return 20 * math.Log(m) / math.Log(10)
}

// Biquad is one second-order section in direct form I.
type Biquad struct {
	k              Coeffs
	x1, x2, y1, y2 float64
}

// NewBiquad returns a section with zero state.
func NewBiquad(k Coeffs) *Biquad { return &Biquad{k: k} }

// Step filters one sample. The float64 conversions stop fused multiply-add,
// so that each product rounds as in the original.
func (f *Biquad) Step(x float64) float64 {
	b, a := f.k.B, f.k.A
	y := float64(b[0]*x) + float64(b[1]*f.x1)
	y = y + float64(b[2]*f.x2)
	y = y - float64(a[1]*f.y1)
	y = y - float64(a[2]*f.y2)
	f.x2, f.x1 = f.x1, x
	f.y2, f.y1 = f.y1, y
	return y
}
