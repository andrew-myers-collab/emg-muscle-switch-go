package emg

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// CSVError is a bad file: header, value, time step, or length (exit 2).
type CSVError struct{ Msg string }

func (e *CSVError) Error() string { return e.Msg }

// ReadCSV reads a "t_s,volts" file with a fixed time step of 1/fs.
func ReadCSV(path string, fs int) (ts, vs []float64, err error) {
	data, rerr := os.ReadFile(path)
	if rerr != nil {
		var pe *os.PathError
		if errors.As(rerr, &pe) {
			rerr = pe.Err
		}
		return nil, nil, &CSVError{fmt.Sprintf("%s: cannot read: %v", path, rerr)}
	}
	lines := strings.Fields(string(data))
	if len(lines) == 0 || lines[0] != "t_s,volts" {
		return nil, nil, &CSVError{path + ": header must be t_s,volts"}
	}
	step := 1.0 / float64(fs)
	for k, line := range lines[1:] {
		row := k + 2
		t, v, ok := parseRow(line)
		if !ok {
			return nil, nil, &CSVError{fmt.Sprintf("%s: line %d: expected t_s,volts", path, row)}
		}
		ts, vs = append(ts, t), append(vs, v)
		if n := len(ts); n > 1 && math.Abs(ts[n-1]-ts[n-2]-step) > 1e-6 {
			return nil, nil, &CSVError{fmt.Sprintf("%s: line %d: time step must be %.3f s", path, row, step)}
		}
	}
	if float64(len(ts)) < CalEnd*float64(fs) {
		return nil, nil, &CSVError{fmt.Sprintf("%s: needs at least %.0f s of data", path, CalEnd)}
	}
	return ts, vs, nil
}

func parseRow(line string) (float64, float64, bool) {
	a, b, found := strings.Cut(line, ",")
	if !found || strings.Contains(b, ",") {
		return 0, 0, false
	}
	t, err1 := strconv.ParseFloat(a, 64)
	v, err2 := strconv.ParseFloat(b, 64)
	return t, v, err1 == nil && err2 == nil
}

// ReportEvent is one event in the report; t_s has 3 decimals.
type ReportEvent struct {
	T    PyFloat `json:"t_s"`
	Kind string  `json:"kind"`
}

// Result is the report of one file. Exit is not part of the JSON.
type Result struct {
	File        string        `json:"file"`
	Calibration *Calibration  `json:"calibration"`
	Events      []ReportEvent `json:"events"`
	Clicks      int           `json:"clicks"`
	Holds       int           `json:"holds"`
	Code        string        `json:"code,omitempty"`
	Error       string        `json:"error,omitempty"`
	Exit        int           `json:"-"`
}

// round3 rounds to 3 decimals, half to even on the exact binary value.
func round3(x float64) float64 {
	r, _ := strconv.ParseFloat(strconv.FormatFloat(x, 'f', 3, 64), 64)
	return r
}

// Analyze calibrates on 0-10 s, then runs the detector on the rest.
func Analyze(path string, mains int, notch bool, fs int) (*Result, error) {
	ts, vs, err := ReadCSV(path, fs)
	if err != nil {
		return nil, err
	}
	res := &Result{File: filepath.Base(path), Events: []ReportEvent{}}
	f := float64(fs)
	start := int(CalEnd * f)
	chain := NewChain(fs, mains, notch)
	var rest, mvc []float64
	var det *Detector
	for i, t := range ts {
		env := chain.Step(vs[i])
		if i < start {
			x := float64(i)
			if RestFrom*f <= x && x < RestTo*f {
				rest = append(rest, env)
			} else if MVCFrom*f <= x && x < MVCTo*f {
				mvc = append(mvc, env)
			}
			continue
		}
		if det == nil {
			cal, err := Calibrate(rest, mvc)
			if err != nil {
				res.Exit, res.Code, res.Error = 1, "CAL002", err.Error()
				return res, nil
			}
			res.Calibration = cal
			det = NewDetector(float64(cal.Mu), float64(cal.MVC), fs)
		}
		for _, e := range det.Step(t, vs[i], env) {
			res.Events = append(res.Events, ReportEvent{PyFloat(round3(e.T)), e.Kind})
			if e.Kind == "fault" {
				res.Exit, res.Code, res.Error = 1, "FLT001", MsgLeadOff
			}
		}
	}
	for _, e := range res.Events {
		switch e.Kind {
		case "press":
			res.Clicks++
		case "hold":
			res.Holds++
		}
	}
	return res, nil
}
