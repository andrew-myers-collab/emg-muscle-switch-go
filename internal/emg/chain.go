package emg

import "math"

// Check is one gain limit of a biquad: Max true means gain <= Limit.
type Check struct {
	F, Gain, Limit float64
	Max, OK        bool
}

// FilterRow is one biquad of the chain with its gain checks.
type FilterRow struct {
	Name   string
	K      Coeffs
	Checks []Check
}

// FilterChecks designs the three biquads and checks their gains.
func FilterChecks(fs, mains int) []FilterRow {
	m := float64(mains)
	specs := []struct {
		name, kind string
		f0, q      float64
		checks     []Check
	}{
		{"high-pass", "highpass", HPHz, ButterQ, []Check{{F: 5, Limit: -20, Max: true}, {F: 100, Limit: -0.5}}},
		{"notch", "notch", m, NotchQ, []Check{{F: m, Limit: -30, Max: true}, {F: m - 10, Limit: -1}, {F: m + 10, Limit: -1}}},
		{"low-pass", "lowpass", LPHz, ButterQ, []Check{{F: 50, Limit: -35, Max: true}, {F: 1, Limit: -0.5}}},
	}
	var rows []FilterRow
	for _, s := range specs {
		k := mustDesign(s.kind, s.f0, s.q, float64(fs))
		for i := range s.checks {
			c := &s.checks[i]
			c.Gain = k.GainDB(c.F, float64(fs))
			if c.Max {
				c.OK = c.Gain <= c.Limit
			} else {
				c.OK = c.Gain >= c.Limit
			}
		}
		rows = append(rows, FilterRow{s.name, k, s.checks})
	}
	return rows
}

// Chain is high-pass, notch (optional), rectify, and envelope low-pass.
type Chain struct {
	hp, notch, lp *Biquad
}

// NewChain makes the chain for a sample rate and a mains frequency.
func NewChain(fs, mains int, notch bool) *Chain {
	f := float64(fs)
	c := &Chain{
		hp: NewBiquad(mustDesign("highpass", HPHz, ButterQ, f)),
		lp: NewBiquad(mustDesign("lowpass", LPHz, ButterQ, f)),
	}
	if notch {
		c.notch = NewBiquad(mustDesign("notch", float64(mains), NotchQ, f))
	}
	return c
}

// Step takes raw ADC volts and returns the envelope.
func (c *Chain) Step(volts float64) float64 {
	y := c.hp.Step(volts - Bias)
	if c.notch != nil {
		y = c.notch.Step(y)
	}
	return c.lp.Step(math.Abs(y))
}
