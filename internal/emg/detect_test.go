package emg

import (
	"reflect"
	"testing"
)

// Span 0.10: on 0.04, off 0.025.
const (
	calMu  = 0.01
	calMVC = 0.11
	hi     = 0.08
	lo     = 0.0
	mid    = 0.03
)

func newDet() *Detector { return NewDetector(calMu, calMVC, 1000) }

// env builds a run-length list: env(10, lo, 50, hi) is 10 x lo then 50 x hi.
func env(pairs ...float64) []float64 {
	var out []float64
	for i := 0; i+1 < len(pairs); i += 2 {
		out = append(out, repeat(int(pairs[i]), pairs[i+1])...)
	}
	return out
}

// feed steps the detector; raw volts wiggle around the bias so that
// FLT001 stays quiet unless volts are given.
func feed(d *Detector, envs, volts []float64, start int) []Event {
	var ev []Event
	for k, e := range envs {
		n := start + k
		v := 1.65 - 0.01
		if n%2 == 1 {
			v = 1.65 + 0.01
		}
		if volts != nil {
			v = volts[k]
		}
		ev = append(ev, d.Step(float64(n)/1000.0, v, e)...)
	}
	return ev
}

func kinds(ev []Event) []string {
	out := []string{}
	for _, e := range ev {
		out = append(out, e.Kind)
	}
	return out
}

func TestOnHold(t *testing.T) {
	tests := []struct {
		name string
		envs []float64
		want []Event
	}{
		{"49 ms does not press", env(10, lo, 49, hi, 200, lo), nil},
		{"50 ms presses at run start", env(10, lo, 50, hi, 200, lo), []Event{{0.010, "press"}, {0.139, "release"}}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := feed(newDet(), tc.envs, nil, 0); !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
}

func TestOffHold(t *testing.T) {
	d := newDet()
	feed(d, env(60, hi, 79, lo), nil, 0)
	if d.State != Pressed {
		t.Fatal("79 ms below off must not release")
	}
	if got := kinds(feed(d, []float64{lo}, nil, 139)); !reflect.DeepEqual(got, []string{"release"}) {
		t.Fatalf("got %v", got)
	}
	if d.State != Idle {
		t.Fatal("want IDLE after release")
	}
}

func TestRefractoryBlocksAPress(t *testing.T) {
	d := newDet()
	ev := feed(d, env(60, hi, 80, lo), nil, 0)                  // release at sample 139
	ev = append(ev, feed(d, env(50, lo, 150, hi), nil, 140)...) // all before 389
	if got := kinds(ev); !reflect.DeepEqual(got, []string{"press", "release"}) {
		t.Fatalf("got %v", got)
	}
	ev = feed(d, env(10, lo, 100, hi), nil, 340)
	if len(ev) != 1 || ev[0] != (Event{0.389, "press"}) {
		t.Fatalf("got %v, want press at 0.389", ev)
	}
}

func TestHysteresisHoldsThroughDip(t *testing.T) {
	ev := feed(newDet(), env(100, hi, 300, mid, 100, hi, 100, lo), nil, 0)
	if got := kinds(ev); !reflect.DeepEqual(got, []string{"press", "release"}) {
		t.Fatalf("got %v", got)
	}
}

func TestHoldEventAt1000ms(t *testing.T) {
	ev := feed(newDet(), env(5, lo, 1100, hi), nil, 0)
	want := []Event{{0.005, "press"}, {1.005, "hold"}}
	if !reflect.DeepEqual(ev, want) {
		t.Fatalf("got %v, want %v", ev, want)
	}
}

func TestKeyActions(t *testing.T) {
	tests := []struct {
		kind, mode string
		want       []string
	}{
		{"press", "tap", []string{"down", "up"}},
		{"release", "tap", nil},
		{"press", "hold", []string{"down"}},
		{"release", "hold", []string{"up"}},
		{"fault", "hold", []string{"up"}},
		{"artifact", "tap", nil},
	}
	for _, tc := range tests {
		if got := KeyActions(tc.kind, tc.mode); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("KeyActions(%s, %s) = %v, want %v", tc.kind, tc.mode, got, tc.want)
		}
	}
}

func TestBaselineTrackingOnlyInIdle(t *testing.T) {
	d := newDet()
	feed(d, repeat(1000, 0.02), nil, 0) // IDLE, below off
	if d.Mu <= 0.013 {
		t.Fatalf("mu %.5f did not track", d.Mu)
	}
	if diff := d.On() - d.Mu; diff < 0.03-1e-9 || diff > 0.03+1e-9 {
		t.Fatalf("span changed: on - mu = %g", diff)
	}
	feed(d, repeat(60, hi), nil, 1000)
	mu := d.Mu
	feed(d, repeat(79, 0.02), nil, 1060) // PRESSED, below off
	if d.State != Pressed || d.Mu != mu {
		t.Fatalf("state %v mu %g, want PRESSED and mu %g", d.State, d.Mu, mu)
	}
}

func TestART001(t *testing.T) {
	// fires: |x| = 1.57 V for 25 ms; press waits until 300 ms after sample 24
	d := newDet()
	rail := append(repeat(25, 3.22), repeat(600, 1.65)...)
	ev := feed(d, repeat(625, hi), rail, 0)
	if ev[0] != (Event{0.019, "artifact"}) {
		t.Fatalf("first event %v, want artifact at 0.019", ev[0])
	}
	var press []float64
	for _, e := range ev {
		if e.Kind == "press" {
			press = append(press, e.T)
		}
	}
	if !reflect.DeepEqual(press, []float64{0.324}) {
		t.Fatalf("press times %v, want [0.324]", press)
	}
	// does not fire: 19 ms near the rail
	volts := append(repeat(19, 3.22), repeat(31, 1.65)...)
	for _, k := range kinds(feed(newDet(), repeat(50, lo), volts, 0)) {
		if k == "artifact" {
			t.Fatal("19 ms must not give ART001")
		}
	}
}

func TestFLT001Rail(t *testing.T) {
	d := newDet()
	// 3.29 V is also an ART001 rail hit, so only the absence of a fault counts here
	for _, k := range kinds(feed(d, repeat(1999, lo), repeat(1999, 3.29), 0)) {
		if k == "fault" {
			t.Fatal("1999 ms near the rail must not give FLT001")
		}
	}
	if got := kinds(feed(d, []float64{lo}, []float64{3.29}, 1999)); !reflect.DeepEqual(got, []string{"fault"}) {
		t.Fatalf("got %v, want fault", got)
	}
	if d.State != Fault || len(d.Step(2.0, 1.65, hi)) != 0 {
		t.Fatal("FAULT must stay and give no events")
	}
}

func TestFLT001Flat(t *testing.T) {
	ev := feed(newDet(), env(2100, lo, 100, hi), repeat(2200, 1.70), 0)
	if want := []Event{{1.999, "fault"}}; !reflect.DeepEqual(ev, want) {
		t.Fatalf("got %v, want %v", ev, want)
	}
}
