# Golden cases

The original `udi-label-checker` is written in Rust. No Rust toolchain exists on the build machine, so the
original could not be run here. Each expected output in this folder is copied from the committed README of
the original: section "Sample output", which is the real demo output of its CI workflow (Linux job).
No expected value was invented.

| Case | Input | Expected stdout | Exit |
|---|---|---|---|
| check-samples | `labels.lbl` (copy of the original sample file) | `check-samples.out` | 1 |
| parse-hibcc | HIBCC payload string | `parse-hibcc.out` | 0 |
| parse-iccbba | ICCBBA payload string | `parse-iccbba.out` | 0 |
| aidc-gs1 | GS1 plain text | `aidc-gs1.out` | 0 |
| hri-gs1 | GS1 payload | `hri-gs1.out` | 0 |
| demo | none | `demo.out` | 0 |

`cases.json` holds the command arguments. The exit codes come from the README rule
"0 = no errors, 1 = one or more errors" and from the assertions in the original `tests/cli.rs`.

The GS1 `parse --aidc` section of the demo is not a separate case: the demo uses `--allow-restricted`
internally, and the original README has no committed output of the plain `parse` command for that string.

The original has no committed full JSON report. The JSON shape is tested with the fragments that the
original `tests/cli.rs` asserts.
