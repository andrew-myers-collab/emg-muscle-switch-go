> **WARNING:** This is a hobby prototype, not a medical device. Electrodes touch the skin. Power the EMG
module from batteries only. Connect the board to a computer only through a USB isolator, or to a laptop
that runs on battery with its charger unplugged. Stop and remove the electrodes if the skin becomes red
or sore. Do not use it to control anything where a missed or false click can cause harm.

# emg-muscle-switch-go

[![ci](https://github.com/andrew-myers-collab/emg-muscle-switch-go/actions/workflows/ci.yml/badge.svg)](https://github.com/andrew-myers-collab/emg-muscle-switch-go/actions/workflows/ci.yml)

A Go port of the Python project `emg-muscle-switch`. Same rules, same rule IDs, same results on the same
synthetic data. Standard library only.

## Problem
Some people cannot press a button but can tense one muscle a little. Commercial EMG switches cost a lot.
This tool turns a surface EMG signal into one key press: it filters the signal, makes an envelope,
calibrates a threshold with hysteresis, and gives press, release, and hold events. The detector is
tested on synthetic signals only. This repository is the PC side only, in Go, so that a reader can
compare it with the Python original.

```
ADC volts -> x = volts - 1.65 -> high-pass 20 Hz -> notch 60 (or 50) Hz -> |y| -> low-pass 6 Hz = env
env -> calibration (0-10 s) -> hysteresis detector -> press / release / hold events
```

## Quick start
Go 1.22 or later.
```
go run . demo                                   # run the 13 synthetic files, compare with the table
go run . run samples/clicks.csv                 # one file, text output
go run . run samples/clicks.csv --format json -o out.json
go run . run samples/hum_50.csv --mains 50
go run . filters --mains 50                     # coefficients and gain checks
go test ./...                                   # unit, rule, input, golden, and demo tests
```
Exit codes for `run`: 0 = ran, 1 = calibration refused (CAL002) or lead-off fault (FLT001), 2 = usage or
CSV error. With more than one file, the highest code wins. `demo` exits 1 on any mismatch. `filters`
exits 1 if a gain check fails. `--mode tap|hold` is accepted for the same meaning as the firmware of the
original; the output lists events, not key reports.

## Sample output
Output of the original on `samples/clicks.csv`; the port must give the same text (golden test):
```
$ go run . run samples/clicks.csv
clicks.csv: 10 click(s), 0 hold(s); on=0.060 V off=0.032 V
  11.079 s  press
  11.407 s  release
  12.581 s  press
  12.911 s  release
  ...
$ go run . demo
clicks.csv       10 click(s)  expected 10     OK
...
lead_off.csv     FLT001       expected FLT001 OK
weak_cal.csv     CAL002       expected CAL002 OK
13 file(s): 13 OK, 0 mismatch
```

## Rules
| Rule | Value | Effect |
|---|---|---|
| CAL001 | rest 1-5 s: mean mu, SD sigma; MVC = 95th percentile (nearest rank) of env on 5-8 s | on = mu + 0.30 (MVC - mu), off = mu + 0.15 (MVC - mu) |
| CAL002 | MVC - mu < 6 sigma or MVC - mu < 0.02 V | `CAL002 signal too weak: check electrodes`, exit 1 |
| Press | env at or above on for 50 ms | one click; press time = first sample of the run |
| Release | env below off for 80 ms | then a 250 ms refractory time |
| Hold | PRESSED for 1000 ms | one `hold` event |
| Baseline | mu += 0.0005 (env - mu) | only in IDLE with env below off; the span stays fixed |
| ART001 | \|x\| > 1.55 V for >= 20 ms | `artifact` event; no run can start until 300 ms after the last such sample |
| FLT001 | raw within 0.05 V of a rail, or SD < 0.0005 V in each 50-sample block, for 2 s | `fault`, `FLT001 lead-off: check electrodes and leads`, exit 1 |

## Design notes
- `internal/emg` is the core: `biquad.go` (RBJ Audio EQ Cookbook biquads, direct form I), `chain.go`,
  `calib.go`, `detect.go`, `analyze.go` (CSV and analysis), `report.go` (text and JSON). `main.go` and
  `demo.go` are the command line.
- The detector is a struct with a `Step(t, volts, env) []Event` method, one sample at a time, as on the
  board. The CLI is a function `run(args, stdout, stderr) int`, so the tests call it in process.
- Same numbers as the original: the settings are package variables (Go folds constant expressions
  exactly, Python does not), the biquad casts each product to `float64` (no fused multiply-add), the mean
  and SD use the Neumaier compensated sum of the Python 3.12+ built-in `sum`, the percentile rounds half
  to even, and event times round to 3 decimals as `round(t, 3)` does.
- The JSON report prints floats in the Python form (`15.0`, `1e-05`) with the same key order and a
  one-space indent.
- Golden files in `golden/` come from the original; see `golden/README.md`.

## Differences from the original
- `generate` is not ported. The synthetic set uses the Gaussian sequence of the Python random module;
  the 13 files it made (seed 3) are copied into `samples/` instead, and `demo` reads them. The demo
  therefore does not write a `demo-out/` folder.
- The CircuitPython firmware (`firmware/code.py`), the USB HID key reports, and the wiring are not ported.
  `KeyActions` (the tap and hold key sequences) is ported and tested.
- Usage errors give exit 2 as in the original, but the usage text is shorter than the argparse text.
  Option names cannot be shortened (argparse accepts `--form` for `--format`). `-h` is a command, not
  an option of each command.
- `cannot read` errors give the Go text of the operating system error, not the Python `[Errno 2]` text.
- A CSV that ends at exactly 10 s: the original text output stops with a Python `KeyError` (exit 1);
  the port prints `<file>: no samples after calibration` and exits 0. The JSON output is the same.
- `filters --fs` refuses 0 and negative values with exit 2; the original stops with a division error.
- CSV values: Python `float` accepts `1_0`; Go `ParseFloat` does not, and Go accepts hex floats. JSON
  strings: non-ASCII file names are written as UTF-8, not as `\u` escapes.
- No rule of the original is left out.

## Limits
- One channel, one key. No gestures, no machine learning, no wireless.
- The synthetic EMG is a simple model. Real EMG, motion, and electrode drift will differ.
- `run` reads a whole CSV; it is not a live tool.
- Nothing here has run on hardware or on a person.

## Related standards
IEC 60601-1 (medical electrical equipment, basic safety; edition 3.2, 2005+AMD1:2012+AMD2:2020) covers
patient isolation and leakage current. This design claims none of it. Other references: W3C Audio EQ
Cookbook (2021 Note, after R. Bristow-Johnson) for the biquads; Merletti, ISEK 1999, "Standards for
Reporting EMG Data"; SENIAM (Hermens et al., 2000) for a 10-20 Hz high-pass; USB HID Usage Tables for the
spacebar code 0x2C.

All data is synthetic. No real EMG recordings or personal data are in this repository.

## License
MIT. See `LICENSE`.
