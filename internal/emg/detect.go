package emg

import "math"

// State of the detector.
type State int

// The three detector states.
const (
	Idle State = iota
	Pressed
	Fault
)

// Event is one detector output.
type Event struct {
	T    float64
	Kind string // press, release, hold, artifact, fault
}

// KeyActions returns the key reports ("down", "up") for one event in mode
// "tap" or "hold". The firmware uses them; the PC report lists events only.
func KeyActions(kind, mode string) []string {
	switch kind {
	case "press":
		if mode == "tap" {
			return []string{"down", "up"}
		}
		return []string{"down"}
	case "release":
		if mode == "hold" {
			return []string{"up"}
		}
	case "fault":
		return []string{"up"} // release the key so that nothing stays held
	}
	return nil
}

// Detector is the hysteresis detector with the ART001 and FLT001 checks.
// Feed one sample at a time with Step.
type Detector struct {
	onN, offN, refN, holdN, artN, supN, faultN int

	Mu, span, on, off float64
	State             State

	i           int     // sample counter
	run         int     // samples in a row with env >= on
	runT        float64 // time of the first sample of the run
	runI        int
	below       int // samples in a row with env < off while PRESSED
	pressI      int
	held        bool
	readyI      int // first sample after the refractory time
	supI        int // first sample after the artifact window
	railHits    int // ART001 samples in a row near a rail
	lead        int // FLT001 samples in a row near a rail
	blkN        int // FLT001 block: count, sum, sum of squares
	blkS, blkSS float64
	flat        int // FLT001 flat samples in a row (whole blocks)
}

// NewDetector starts in IDLE with the calibrated baseline and span.
func NewDetector(mu, mvc float64, fs int) *Detector {
	n := func(ms int) int { return int(math.RoundToEven(float64(ms*fs) / 1000.0)) }
	d := &Detector{
		onN: n(OnHoldMS), offN: n(OffHold), refN: n(Refract), holdN: n(HoldMS),
		artN: n(ArtMS), supN: n(ArtSupMS), faultN: n(FaultMS),
		Mu: mu, span: mvc - mu, // the span stays fixed after calibration
	}
	d.on, d.off = Thresholds(d.Mu, d.span)
	return d
}

// On returns the current on threshold.
func (d *Detector) On() float64 { return d.on }

// leadOff updates the FLT001 counters and reports a lead-off fault.
func (d *Detector) leadOff(volts float64) bool {
	if volts < RailV || volts > VMax-RailV {
		d.lead++
	} else {
		d.lead = 0
	}
	d.blkN++
	d.blkS += volts
	d.blkSS += float64(volts * volts)
	if d.blkN == FlatBlk {
		n := float64(d.blkN)
		m := d.blkS / n
		sd := math.Sqrt(math.Max(d.blkSS/n-float64(m*m), 0))
		if sd < FlatSD {
			d.flat += d.blkN
		} else {
			d.flat = 0
		}
		d.blkN, d.blkS, d.blkSS = 0, 0, 0
	}
	return d.lead >= d.faultN || d.flat >= d.faultN
}

// Step takes the time, the raw volts, and the envelope of one sample.
func (d *Detector) Step(t, volts, env float64) []Event {
	if d.State == Fault {
		return nil
	}
	i := d.i
	d.i++
	if d.leadOff(volts) {
		d.State = Fault
		return []Event{{t, "fault"}}
	}
	var ev []Event
	if math.Abs(volts-Bias) > ArtV {
		d.railHits++
		if d.railHits == d.artN {
			ev = append(ev, Event{t, "artifact"})
		}
		if d.railHits >= d.artN {
			d.supI = i + d.supN
		}
	} else {
		d.railHits = 0
	}
	if d.State == Idle {
		// a run counts only after the refractory and artifact windows
		if env >= d.on && i >= d.readyI && i >= d.supI {
			if d.run == 0 {
				d.runT, d.runI = t, i
			}
			d.run++
			if d.run >= d.onN {
				d.State, d.pressI = Pressed, d.runI
				d.held, d.below = false, 0
				ev = append(ev, Event{d.runT, "press"})
			}
			return ev
		}
		d.run = 0
		if env < d.off { // track the baseline only at rest
			d.Mu += float64(BaseRate * (env - d.Mu))
			d.on, d.off = Thresholds(d.Mu, d.span)
		}
		return ev
	}
	if !d.held && i-d.pressI >= d.holdN {
		d.held = true
		ev = append(ev, Event{t, "hold"})
	}
	if env < d.off {
		d.below++
		if d.below >= d.offN {
			d.State, d.run, d.readyI = Idle, 0, i+d.refN
			ev = append(ev, Event{t, "release"})
		}
	} else {
		d.below = 0
	}
	return ev
}
