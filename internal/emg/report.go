package emg

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"
)

// PyFloat prints in JSON as the shortest round-trip form with the
// Python rules: "15.0" not "15", and an exponent below 1e-4 or from 1e16.
type PyFloat float64

// String gives the Python repr of the value.
func (f PyFloat) String() string {
	v := float64(f)
	a := math.Abs(v)
	if v == 0 || (a >= 1e-4 && a < 1e16) {
		s := strconv.FormatFloat(v, 'f', -1, 64)
		if !strings.Contains(s, ".") {
			s += ".0"
		}
		return s
	}
	return strconv.FormatFloat(v, 'e', -1, 64)
}

// MarshalJSON writes the Python repr.
func (f PyFloat) MarshalJSON() ([]byte, error) { return []byte(f.String()), nil }

// JSONReport gives {"files": [...]} with an indent of one space.
func JSONReport(results []*Result) string {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", " ")
	if results == nil {
		results = []*Result{}
	}
	if err := enc.Encode(map[string][]*Result{"files": results}); err != nil {
		panic(err) // the types above always encode
	}
	return buf.String()
}

// TextReport gives the text report of one file.
func TextReport(r *Result) string {
	var b strings.Builder
	c := r.Calibration
	if c == nil {
		if r.Error == "" {
			// the file ends at 10 s: calibration has no sample to run on
			return r.File + ": no samples after calibration\n"
		}
		return r.File + ": " + r.Error + "\n"
	}
	fmt.Fprintf(&b, "%s: %d click(s), %d hold(s); on=%.3f V off=%.3f V\n",
		r.File, r.Clicks, r.Holds, float64(c.On), float64(c.Off))
	for _, e := range r.Events {
		fmt.Fprintf(&b, "  %.3f s  %s\n", float64(e.T), e.Kind)
	}
	if r.Error != "" {
		fmt.Fprintf(&b, "  %s\n", r.Error)
	}
	return b.String()
}
