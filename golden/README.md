# Golden files

Each folder is one case. The expected files are the output of the original Python project
(`emg-muscle-switch`, Python 3.14) on the same input. They were not written by hand.

| File | Content |
|---|---|
| `args.txt` | The command line, relative to the repository root. |
| `expected.json` | Output of the original with `--format json` added. |
| `expected.txt` | Text output of the original. |
| `exit_code.txt` | Exit code of the original. |

Cases:
- 13 run cases, one per file of the synthetic set (seed 3): `clicks` is the clean case; `artifacts`,
  `lead_off` (FLT001), `twitches`, `chatter`, and `hum_heavy` have planted defects; `weak_cal` (CAL002) is
  a refusal. The inputs are in `samples/` (copies of the synthetic set of the original, byte for byte),
  so that the 4 MB of CSV is not stored twice.
- `exactly_10s`: edge case, a file that ends at 10 s, so no sample reaches the detector. The input is in
  this folder. Only the JSON output is golden: the text output of the original stops with a `KeyError`
  for this file (see "Differences from the original" in the main README).
- `filters_60`, `filters_50`: the `filters` command for 60 Hz and 50 Hz mains.

The test `TestGolden` in `main_test.go` runs every case. Counts, event kinds, and event times must be
equal; the calibration numbers must agree to 1e-9 (relative), because the last digit of a 17-digit
float can change with the math library of the platform. Text output must be equal character for
character.
