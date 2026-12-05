package emg

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeFile(t *testing.T, name, body string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

// Messages are word for word those of the original (except the OS text
// of "cannot read").
func TestReadCSVErrors(t *testing.T) {
	tests := []struct {
		name, body, want string
	}{
		{"empty file", "", ": header must be t_s,volts"},
		{"bad header", "t,v\n0.000,1.65\n", ": header must be t_s,volts"},
		{"bad value", "t_s,volts\n0.000,1.65\n0.001,abc\n", ": line 3: expected t_s,volts"},
		{"three fields", "t_s,volts\n0.000,1.65,9\n", ": line 2: expected t_s,volts"},
		{"bad time step", "t_s,volts\n0.000,1.65\n0.002,1.65\n", ": line 3: time step must be 0.001 s"},
		{"too short", "t_s,volts\n0.000,1.65\n0.001,1.65\n", ": needs at least 10 s of data"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			p := writeFile(t, "in.csv", tc.body)
			_, _, err := ReadCSV(p, 1000)
			var ce *CSVError
			if !errors.As(err, &ce) || ce.Msg != p+tc.want {
				t.Fatalf("got %v, want %s%s", err, p, tc.want)
			}
		})
	}
}

func TestReadCSVMissingFile(t *testing.T) {
	p := filepath.Join(t.TempDir(), "nofile.csv")
	_, _, err := ReadCSV(p, 1000)
	var ce *CSVError
	if !errors.As(err, &ce) || !strings.HasPrefix(ce.Msg, p+": cannot read: ") {
		t.Fatalf("got %v", err)
	}
}

func TestReadCSVAcceptsCRLF(t *testing.T) {
	var b strings.Builder
	b.WriteString("t_s,volts\r\n")
	for i := 0; i < 10000; i++ {
		b.WriteString("0.000,1.6500\r\n")
	}
	// all times equal: the step check must refuse line 3
	_, _, err := ReadCSV(writeFile(t, "crlf.csv", b.String()), 1000)
	if err == nil || !strings.HasSuffix(err.Error(), ": line 3: time step must be 0.001 s") {
		t.Fatalf("got %v", err)
	}
}

func TestTextReportForFileThatEndsAt10s(t *testing.T) {
	r := &Result{File: "x.csv", Events: []ReportEvent{}}
	if got := TextReport(r); got != "x.csv: no samples after calibration\n" {
		t.Fatalf("got %q", got)
	}
}

func TestJSONReportEmptyAndCAL002(t *testing.T) {
	r := &Result{File: "w.csv", Events: []ReportEvent{}, Code: "CAL002", Error: MsgWeak, Exit: 1}
	want := "{\n \"files\": [\n  {\n   \"file\": \"w.csv\",\n   \"calibration\": null,\n   \"events\": [],\n" +
		"   \"clicks\": 0,\n   \"holds\": 0,\n   \"code\": \"CAL002\",\n   \"error\": \"" + MsgWeak + "\"\n  }\n ]\n}\n"
	if got := JSONReport([]*Result{r}); got != want {
		t.Fatalf("got\n%s\nwant\n%s", got, want)
	}
	if got := JSONReport(nil); got != "{\n \"files\": []\n}\n" {
		t.Fatalf("empty report %q", got)
	}
}
