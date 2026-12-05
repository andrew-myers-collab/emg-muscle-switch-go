// Package emg turns a surface EMG signal into press, release, and hold events.
package emg

// The settings are variables, not constants: Go folds constant expressions
// exactly, and the detector must compare with the same float64 values
// (for example VMax - RailV) that a runtime subtraction gives.
var (
	FS       = 1000   // sample rate, Hz
	HPHz     = 20.0   // high-pass corner, Hz
	NotchQ   = 30.0   // notch quality factor
	LPHz     = 6.0    // envelope low-pass corner, Hz
	OnFrac   = 0.30   // on threshold, fraction of the calibrated span
	OffFrac  = 0.15   // off threshold, fraction of the calibrated span
	OnHoldMS = 50     // envelope must stay >= on this long to press
	OffHold  = 80     // envelope must stay < off this long to release, ms
	Refract  = 250    // no new press this long after a release, ms
	HoldMS   = 1000   // PRESSED this long gives a hold event
	MainsHz  = 60     // hum frequency for the notch
	Bias     = 1.65   // front-end bias, V
	VMax     = 3.3    // ADC full scale, V
	ButterQ  = 0.7071 // Q for the high-pass and low-pass biquads
	RestFrom = 1.0    // rest window for mu and sigma, s
	RestTo   = 5.0
	MVCFrom  = 5.0 // squeeze window for MVC, s
	MVCTo    = 8.0
	CalEnd   = 10.0   // detection starts here, s
	CalSigma = 6.0    // CAL002: span must be >= this many sigma
	CalSpan  = 0.02   // CAL002: span must be >= this, V
	BaseRate = 0.0005 // baseline tracking rate per sample
	ArtV     = 1.55   // ART001: |x| above this is near a rail, V
	ArtMS    = 20     // ART001: minimum time near a rail
	ArtSupMS = 300    // ART001: no press this long after the last rail sample
	RailV    = 0.05   // FLT001: raw volts within this of a rail, V
	FlatSD   = 0.0005 // FLT001: raw SD below this is flat, V
	FlatBlk  = 50     // FLT001: samples per SD block
	FaultMS  = 2000   // FLT001: condition must last this long
)

// Messages of the rules, word for word as in the original.
const (
	MsgWeak    = "CAL002 signal too weak: check electrodes"
	MsgLeadOff = "FLT001 lead-off: check electrodes and leads"
)
