package emg

import (
	"errors"
	"math"
	"sort"
)

// ErrWeak is the CAL002 refusal.
var ErrWeak = errors.New(MsgWeak)

// Calibration is the CAL001 result. The JSON keys keep the original order.
type Calibration struct {
	Mu    PyFloat `json:"mu"`
	Sigma PyFloat `json:"sigma"`
	MVC   PyFloat `json:"mvc"`
	On    PyFloat `json:"on"`
	Off   PyFloat `json:"off"`
}

// Sum adds with the Neumaier compensation, as the built-in sum of
// Python 3.12 and later does, so that the mean and SD match the original.
func Sum(values []float64) float64 {
	s, c := 0.0, 0.0
	for _, x := range values {
		t := s + x
		if math.Abs(s) >= math.Abs(x) {
			c += (s - t) + x
		} else {
			c += (x - t) + s
		}
		s = t
	}
	if c != 0 && !math.IsInf(c, 0) && !math.IsNaN(c) {
		s += c
	}
	return s
}

// MeanSD returns the mean and the population standard deviation.
func MeanSD(values []float64) (float64, float64) {
	n := float64(len(values))
	mu := Sum(values) / n
	sq := make([]float64, len(values))
	for i, v := range values {
		d := v - mu
		sq[i] = d * d
	}
	return mu, math.Sqrt(Sum(sq) / n)
}

// Percentile returns the nearest-rank percentile p (0-100); ties round to even.
func Percentile(values []float64, p float64) float64 {
	s := append([]float64(nil), values...)
	sort.Float64s(s)
	return s[int(math.RoundToEven(p/100.0*float64(len(s)-1)))]
}

// Thresholds returns (on, off) for a baseline mu and a span MVC - mu.
func Thresholds(mu, span float64) (float64, float64) {
	return mu + float64(OnFrac*span), mu + float64(OffFrac*span)
}

// Calibrate gives CAL001 thresholds, or ErrWeak (CAL002) when the
// span MVC - mu is under 6 sigma or under 0.02 V.
func Calibrate(rest, mvcEnv []float64) (*Calibration, error) {
	mu, sigma := MeanSD(rest)
	mvc := Percentile(mvcEnv, 95)
	span := mvc - mu
	if span < CalSigma*sigma || span < CalSpan {
		return nil, ErrWeak
	}
	on, off := Thresholds(mu, span)
	return &Calibration{PyFloat(mu), PyFloat(sigma), PyFloat(mvc), PyFloat(on), PyFloat(off)}, nil
}
