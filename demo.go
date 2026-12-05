package main

import (
	"fmt"
	"io"
	"path/filepath"

	"example.com/emg-muscle-switch-go/internal/emg"
)

// expected is the result table of the synthetic set (seed 3), in the
// order of the original. minArtifacts and holds < 0 mean "no check".
type expected struct {
	name         string
	exit, clicks int
	code         string
	mains        int
	holds        int
	minArtifacts int
}

var expectedSet = []expected{
	{name: "clicks.csv", clicks: 10, holds: -1},
	{name: "weak_clicks.csv", clicks: 10, holds: -1},
	{name: "too_weak.csv", clicks: 0, holds: -1},
	{name: "twitches.csv", clicks: 0, holds: -1},
	{name: "hum_heavy.csv", clicks: 10, holds: -1},
	{name: "hum_50.csv", clicks: 10, holds: -1, mains: 50},
	{name: "artifacts.csv", clicks: 0, holds: -1, minArtifacts: 2},
	{name: "holds.csv", clicks: 3, holds: 3},
	{name: "rapid.csv", clicks: 5, holds: -1},
	{name: "chatter.csv", clicks: 1, holds: -1},
	{name: "fatigue.csv", clicks: 12, holds: -1},
	{name: "lead_off.csv", exit: 1, code: "FLT001", holds: -1},
	{name: "weak_cal.csv", exit: 1, code: "CAL002", holds: -1},
}

// matches reports whether one result agrees with its expected entry.
func (e expected) matches(r *emg.Result) bool {
	if r.Exit != e.exit || r.Code != e.code {
		return false
	}
	if e.exit == 0 && r.Clicks != e.clicks {
		return false
	}
	if e.holds >= 0 && r.Holds != e.holds {
		return false
	}
	arts := 0
	for _, ev := range r.Events {
		if ev.Kind == "artifact" {
			arts++
		}
	}
	return arts >= e.minArtifacts
}

// cmdDemo runs the 13 sample files and compares each with the table.
func cmdDemo(dir string, stdout io.Writer) int {
	bad := 0
	for _, e := range expectedSet {
		mains := e.mains
		if mains == 0 {
			mains = emg.MainsHz
		}
		got, ok := "", false
		r, err := emg.Analyze(filepath.Join(dir, e.name), mains, true, emg.FS)
		switch {
		case err != nil:
			got = "error"
			fmt.Fprintf(stdout, "error: %v\n", err)
		case r.Code != "":
			got, ok = r.Code, e.matches(r)
		default:
			got, ok = fmt.Sprintf("%d click(s)", r.Clicks), e.matches(r)
		}
		want := e.code
		if want == "" {
			want = fmt.Sprint(e.clicks)
		}
		verdict := "MISMATCH"
		if ok {
			verdict = "OK"
		} else {
			bad++
		}
		fmt.Fprintf(stdout, "%-16s %-12s expected %-6s %s\n", e.name, got, want, verdict)
	}
	n := len(expectedSet)
	fmt.Fprintf(stdout, "%d file(s): %d OK, %d mismatch\n", n, n-bad, bad)
	if bad > 0 {
		return 1
	}
	return 0
}
