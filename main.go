// Command emg-muscle-switch-go turns a surface EMG signal (CSV) into
// press, release, and hold events. Commands: run, filters, demo.
package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	"example.com/emg-muscle-switch-go/internal/emg"
)

const usage = `usage: emg-muscle-switch-go <command> [options]
  run CSV [CSV ...] [--mains 50|60] [--mode tap|hold] [--format text|json] [-o OUT]
  filters [--fs N] [--mains 50|60]
  demo
`

// usageError gives exit code 2, as argparse does.
type usageError struct{ msg string }

func (e usageError) Error() string { return e.msg }

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

// run executes one command and returns the exit code.
func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		return fail(stderr, usageError{"the following arguments are required: command"})
	}
	var code int
	var err error
	switch args[0] {
	case "run":
		code, err = cmdRun(args[1:], stdout, stderr)
	case "filters":
		code, err = cmdFilters(args[1:], stdout)
	case "demo":
		if len(args) > 1 {
			err = usageError{"unrecognized arguments: " + strings.Join(args[1:], " ")}
		} else {
			code = cmdDemo("samples", stdout)
		}
	case "-h", "--help":
		fmt.Fprint(stdout, usage)
	default:
		err = usageError{fmt.Sprintf("invalid command: %q (choose from run, filters, demo)", args[0])}
	}
	if err != nil {
		return fail(stderr, err)
	}
	return code
}

func fail(stderr io.Writer, err error) int {
	var ue usageError
	if errors.As(err, &ue) {
		fmt.Fprint(stderr, usage)
	}
	fmt.Fprintf(stderr, "error: %v\n", err)
	return 2
}

// parseFlags splits args into positionals and option values. Each option
// takes one value, as "--opt value" or "--opt=value".
func parseFlags(args []string, allowed map[string][]string) (map[string]string, []string, error) {
	opts := map[string]string{}
	var pos []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		if !strings.HasPrefix(a, "-") || a == "-" {
			pos = append(pos, a)
			continue
		}
		name, val, hasVal := strings.Cut(a, "=")
		choices, ok := allowed[name]
		if !ok {
			return nil, nil, usageError{"unrecognized arguments: " + a}
		}
		if !hasVal {
			if i+1 >= len(args) {
				return nil, nil, usageError{"argument " + name + ": expected one argument"}
			}
			i++
			val = args[i]
		}
		if choices != nil && !contains(choices, val) {
			return nil, nil, usageError{fmt.Sprintf("argument %s: invalid choice: '%s' (choose from %s)",
				name, val, strings.Join(choices, ", "))}
		}
		opts[name] = val
	}
	return opts, pos, nil
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

func intOpt(opts map[string]string, name string, def int) (int, error) {
	s, ok := opts[name]
	if !ok {
		return def, nil
	}
	n, err := strconv.Atoi(s)
	if err != nil || n <= 0 {
		return 0, usageError{fmt.Sprintf("argument %s: invalid int value: '%s'", name, s)}
	}
	return n, nil
}

var mainsChoices = []string{"50", "60"}

func cmdRun(args []string, stdout, stderr io.Writer) (int, error) {
	opts, files, err := parseFlags(args, map[string][]string{
		"--mains": mainsChoices, "--mode": {"tap", "hold"},
		"--format": {"text", "json"}, "-o": nil,
	})
	if err != nil {
		return 0, err
	}
	if len(files) == 0 {
		return 0, usageError{"the following arguments are required: csv"}
	}
	mains, _ := intOpt(opts, "--mains", emg.MainsHz)
	// --mode is accepted for the firmware meaning; the report lists events.
	var results []*emg.Result
	code := 0
	for _, path := range files {
		res, err := emg.Analyze(path, mains, true, emg.FS)
		if err != nil {
			fmt.Fprintf(stderr, "error: %v\n", err)
			code = 2
			continue
		}
		results = append(results, res)
		code = max(code, res.Exit)
	}
	var text string
	if opts["--format"] == "json" {
		text = emg.JSONReport(results)
	} else {
		var b strings.Builder
		for _, r := range results {
			b.WriteString(emg.TextReport(r))
		}
		text = b.String()
	}
	if out, ok := opts["-o"]; ok {
		if err := os.WriteFile(out, []byte(text), 0o644); err != nil {
			fmt.Fprintf(stderr, "error: %v\n", err)
			return 2, nil
		}
	} else {
		fmt.Fprint(stdout, text)
	}
	return code, nil
}

func cmdFilters(args []string, stdout io.Writer) (int, error) {
	opts, pos, err := parseFlags(args, map[string][]string{"--fs": nil, "--mains": mainsChoices})
	if err != nil {
		return 0, err
	}
	if len(pos) > 0 {
		return 0, usageError{"unrecognized arguments: " + strings.Join(pos, " ")}
	}
	fs, err := intOpt(opts, "--fs", emg.FS)
	if err != nil {
		return 0, err
	}
	mains, _ := intOpt(opts, "--mains", emg.MainsHz)
	allOK := true
	for _, row := range emg.FilterChecks(fs, mains) {
		b, a := row.K.B, row.K.A
		fmt.Fprintf(stdout, "%s: b = [%.10f, %.10f, %.10f]  a = [1, %.10f, %.10f]\n", row.Name, b[0], b[1], b[2], a[1], a[2])
		for _, c := range row.Checks {
			allOK = allOK && c.OK
			op, verdict := ">=", "FAIL"
			if c.Max {
				op = "<="
			}
			if c.OK {
				verdict = "PASS"
			}
			fmt.Fprintf(stdout, "  %6.1f Hz  %8.2f dB  %s %.1f dB  %s\n", c.F, c.Gain, op, c.Limit, verdict)
		}
	}
	if allOK {
		return 0, nil
	}
	return 1, nil
}
