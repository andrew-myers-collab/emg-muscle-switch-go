package main

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

func runCLI(args ...string) (int, string, string) {
	var out, errOut bytes.Buffer
	code := run(args, &out, &errOut)
	return code, out.String(), errOut.String()
}

func readText(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return strings.ReplaceAll(string(b), "\r\n", "\n")
}

var keyRE = regexp.MustCompile(`"([a-z_]+)":`)

// sameJSON compares two values; numbers must agree to 1e-9 (relative).
func sameJSON(got, want any) bool {
	switch w := want.(type) {
	case map[string]any:
		g, ok := got.(map[string]any)
		if !ok || len(g) != len(w) {
			return false
		}
		for k, v := range w {
			if !sameJSON(g[k], v) {
				return false
			}
		}
		return true
	case []any:
		g, ok := got.([]any)
		if !ok || len(g) != len(w) {
			return false
		}
		for i := range w {
			if !sameJSON(g[i], w[i]) {
				return false
			}
		}
		return true
	case float64:
		g, ok := got.(float64)
		return ok && math.Abs(g-w) <= 1e-9*math.Max(1, math.Abs(w))
	default:
		return got == want
	}
}

// TestGolden runs each case of golden/ and compares with the output of
// the original: exit code, JSON report (keys in order), and text report.
func TestGolden(t *testing.T) {
	dirs, _ := filepath.Glob(filepath.Join("golden", "*", "args.txt"))
	if len(dirs) < 3 {
		t.Fatalf("want 3 or more golden cases, found %d", len(dirs))
	}
	for _, argsFile := range dirs {
		dir := filepath.Dir(argsFile)
		t.Run(filepath.Base(dir), func(t *testing.T) {
			args := strings.Fields(readText(t, argsFile))
			wantCode, _ := strconv.Atoi(strings.TrimSpace(readText(t, filepath.Join(dir, "exit_code.txt"))))
			if p := filepath.Join(dir, "expected.json"); fileExists(p) {
				code, out, _ := runCLI(append(args, "--format", "json")...)
				want := readText(t, p)
				var g, w any
				if err := json.Unmarshal([]byte(out), &g); err != nil {
					t.Fatalf("bad JSON: %v\n%s", err, out)
				}
				_ = json.Unmarshal([]byte(want), &w)
				if code != wantCode || !sameJSON(g, w) {
					t.Fatalf("exit %d (want %d), JSON differs:\n%s", code, wantCode, out)
				}
				if gk, wk := keyRE.FindAllString(out, -1), keyRE.FindAllString(want, -1); strings.Join(gk, " ") != strings.Join(wk, " ") {
					t.Fatalf("key order differs:\n%v\n%v", gk, wk)
				}
			}
			if p := filepath.Join(dir, "expected.txt"); fileExists(p) {
				code, out, _ := runCLI(args...)
				if want := readText(t, p); code != wantCode || out != want {
					t.Fatalf("exit %d (want %d)\ngot:\n%s\nwant:\n%s", code, wantCode, out, want)
				}
			}
		})
	}
}

func fileExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

func TestUsageErrorsExit2(t *testing.T) {
	tests := []struct {
		name string
		args []string
	}{
		{"no command", nil},
		{"unknown command", []string{"bogus"}},
		{"generate is not ported", []string{"generate", "out"}},
		{"run without file", []string{"run"}},
		{"bad mains", []string{"run", "samples/clicks.csv", "--mains", "55"}},
		{"bad format", []string{"run", "samples/clicks.csv", "--format=xml"}},
		{"bad mode", []string{"run", "samples/clicks.csv", "--mode", "toggle"}},
		{"wrong option", []string{"run", "samples/clicks.csv", "--bogus", "1"}},
		{"option without value", []string{"run", "samples/clicks.csv", "--mains"}},
		{"filters bad fs", []string{"filters", "--fs", "abc"}},
		{"demo with argument", []string{"demo", "x"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			code, out, errOut := runCLI(tc.args...)
			if code != 2 || out != "" || !strings.Contains(errOut, "error: ") {
				t.Fatalf("exit %d, stdout %q, stderr %q", code, out, errOut)
			}
		})
	}
}

func TestCSVErrorsExit2(t *testing.T) {
	dir := t.TempDir()
	bad := filepath.Join(dir, "bad.csv")
	empty := filepath.Join(dir, "empty.csv")
	os.WriteFile(bad, []byte("t,v\n0.000,1.65\n"), 0o644)
	os.WriteFile(empty, nil, 0o644)
	tests := []struct {
		name, path, want string
	}{
		{"missing file", filepath.Join(dir, "nofile.csv"), ": cannot read: "},
		{"empty file", empty, ": header must be t_s,volts"},
		{"bad header", bad, ": header must be t_s,volts"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			code, _, errOut := runCLI("run", tc.path)
			if code != 2 || !strings.HasPrefix(errOut, "error: "+tc.path+tc.want) {
				t.Fatalf("exit %d, stderr %q", code, errOut)
			}
		})
	}
}

// One bad file gives exit 2 and the good files still print, as in the original.
func TestRunManyFilesKeepsTheHighestExit(t *testing.T) {
	code, out, errOut := runCLI("run", "nofile.csv", "samples/clicks.csv", "samples/weak_cal.csv")
	if code != 2 || !strings.Contains(errOut, "nofile.csv") {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	if !strings.HasPrefix(out, "clicks.csv: 10 click(s)") || !strings.Contains(out, "weak_cal.csv: CAL002 signal too weak") {
		t.Fatalf("stdout %q", out)
	}
	if code, _, _ := runCLI("run", "samples/clicks.csv", "samples/lead_off.csv"); code != 1 {
		t.Fatalf("FLT001 in a set: exit %d, want 1", code)
	}
}

func TestRunWritesOutFile(t *testing.T) {
	p := filepath.Join(t.TempDir(), "out.json")
	code, out, _ := runCLI("run", "samples/rapid.csv", "--mode", "hold", "--format", "json", "-o", p)
	if code != 0 || out != "" {
		t.Fatalf("exit %d, stdout %q", code, out)
	}
	if s := readText(t, p); !strings.Contains(s, `"clicks": 5,`) {
		t.Fatalf("out file:\n%s", s)
	}
}

func TestFiltersExit0(t *testing.T) {
	code, out, _ := runCLI("filters", "--fs=1000")
	if code != 0 || strings.Count(out, "PASS") != 7 {
		t.Fatalf("exit %d\n%s", code, out)
	}
}

func TestDemo(t *testing.T) {
	code, out, _ := runCLI("demo")
	if code != 0 {
		t.Fatalf("demo exit %d\n%s", code, out)
	}
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if len(lines) != 14 || lines[13] != "13 file(s): 13 OK, 0 mismatch" {
		t.Fatalf("demo output:\n%s", out)
	}
	if lines[0] != "clicks.csv       10 click(s)  expected 10     OK" ||
		lines[11] != "lead_off.csv     FLT001       expected FLT001 OK" {
		t.Fatalf("demo lines differ from the original:\n%s", out)
	}
}

func TestDemoMissingSamplesExit1(t *testing.T) {
	var out bytes.Buffer
	if code := cmdDemo(t.TempDir(), &out); code != 1 || !strings.Contains(out.String(), "13 mismatch") {
		t.Fatalf("exit %d\n%s", code, out.String())
	}
}
