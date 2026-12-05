# udi-label-checker-go

[![ci](https://github.com/andrew-myers-collab/udi-label-checker-go/actions/workflows/ci.yml/badge.svg)](https://github.com/andrew-myers-collab/udi-label-checker-go/actions/workflows/ci.yml)

A Go port of `udi-label-checker` (Rust). Same command names, options, rule IDs, messages, and exit codes,
checked against golden files taken from the original.

## Problem

A medical device label shows the UDI two times: as plain text (HRI) and as a barcode payload (AIDC).
The label also prints the expiry date, the manufacturing date, the lot, and the serial number.
Small differences between these forms are hard to see by eye: a missing separator, a wrong check digit
or check character, a printed expiry that is not the encoded expiry, or a printed lot that is not in the UDI.
`udicheck` parses UDI strings in the formats of the three FDA-accredited issuing agencies (GS1, HIBCC, ICCBBA),
checks them against public format rules, and compares them with the printed label fields.
This port uses the Go standard library only.

## Quick start

You need Go 1.22 or later.

```
go run . demo
go run . check --ref-year 2026 --allow-restricted samples/labels.lbl
go run . check --format json --ref-year 2026 --allow-restricted samples/labels.lbl
go run . parse --aidc "+A999DEMO10010/\$\$3281130DEMOLOT1001/SDEMOSN0001T"
go run . aidc "(01)02000000000015(17)281130(10)DEMO-LOT-1001(21)DEMO-SN-0001"
go run . hri "]d201020000000000151728113010DEMO-LOT-1001<GS>21DEMO-SN-0001"
go test ./...
```

Commands:

```
udicheck check FILE [--ref-year YYYY] [--format text|json] [--allow-restricted]
udicheck parse [--aidc] [--agency gs1|hibcc|iccbba] [--ref-year YYYY] [--json] STRING
udicheck aidc HRI        (GS1 only)
udicheck hri PAYLOAD     (GS1 only)
udicheck demo
```

Exit codes: 0 = no errors (warnings are allowed), 1 = one or more errors, 2 = usage error or unreadable file.
`--ref-year` sets the reference year for the GS1 century rule. The default is the current year (UTC).
`--allow-restricted` turns off UDI013 (the synthetic samples use a restricted GTIN range).

## Sample output

The expected demo output below is copied from the README of the original (`golden/demo.out`).
The golden test `TestGolden/demo` compares the port output with it line for line.

```
udicheck demo (options: --ref-year 2026 --allow-restricted)

$ udicheck parse --aidc ']d201020000000000151728113010DEMO-LOT-1001<GS>21DEMO-SN-0001'
agency: gs1
  [3] 01 GTIN: (01)02000000000015
  [19] 17 EXPIRY: (17)281130
  [27] 10 LOT: (10)DEMO-LOT-1001
  [43] 21 SERIAL: (21)DEMO-SN-0001

$ udicheck parse --aidc '+A999DEMO10010/$$3281130DEMOLOT1001/SDEMOSN0001T'
agency: hibcc
  [1] + PRIMARY DI: LIC A999 PCN DEMO1001 unit of measure 0
  [15] $$3 EXPIRY + LOT: expiry 2028-11-30, lot DEMOLOT1001
  [36] /S SERIAL: DEMOSN0001

$ udicheck parse --aidc '=/A9999DEMO10T0001=,000001=>028334&,1000000DEMOLOT00001'
agency: iccbba
  [0] =/ DI: A9999DEMO10T0001
  [18] =, SERIAL: 000001
  [26] => EXPIRY: 2028-11-29
  [34] &,1 LOT: 000000DEMOLOT00001

$ udicheck aidc '(01)02000000000015(17)281130(10)DEMO-LOT-1001(21)DEMO-SN-0001'
]d201020000000000151728113010DEMO-LOT-1001<GS>21DEMO-SN-0001

$ udicheck hri ']d201020000000000151728113010DEMO-LOT-1001<GS>21DEMO-SN-0001'
(01)02000000000015(17)281130(10)DEMO-LOT-1001(21)DEMO-SN-0001

$ udicheck check samples/labels.lbl
DEMO-LBL-002: UDI004 error: GTIN 02000000000023 has check digit 3, expected 2
DEMO-LBL-003: UDI005 error: AI (17) value '270230' is not a real YYMMDD date
DEMO-LBL-004: UDI006 error: AI (10) 'DEMO-LOT-ABCDEFGH-004' has 21 characters, maximum 20 (GS1: 20, set 82)
DEMO-LBL-005: UDI006 error: AI (10) 'DEMO-LOT#1005' has the bad character '#' (GS1: 20, set 82)
DEMO-LBL-006: LBL001 error: printed_expiry '11/30/2028' is not a real YYYY-MM-DD date (21 CFR 801.18)
DEMO-LBL-007: UDI008 error: 10 plain text 'DEMO-LOT-1007', payload 'DEMO-LOT-100721DEMO-SN-0007'; 21 in plain text only
DEMO-LBL-008: LBL003 error: printed_lot is printed, but the UDI has no lot element (21 CFR 801.40(b))
DEMO-LBL-009: UDI010 error: <FNC1> at payload position 42; only a leading <FNC1> is allowed
DEMO-LBL-010: UDI011 warning: AI 01 is element 2 of 4, not the first
DEMO-LBL-012: UDI012 error: 21 appears more than once
DEMO-LBL-014: HIB001 error: check character is 'X', expected '+'
DEMO-LBL-015: LBL002 error: printed_expiry 2028-12-31 differs from the encoded expiry 2028-11-30
DEMO-LBL-017: ICB001 error: &,1 LOT '00000DEMOLOT00017' must be 18 characters A-Z/0-9
DEMO-LBL-018: UDI005 error: => EXPIRY '028367' is not a real YYYJJJ date
18 label(s), 13 error(s), 1 warning(s)
```

Text lines have the form `LABEL-ID: RULE SEVERITY: message`. The last line is
`N label(s), E error(s), W warning(s)`. The JSON report (`--format json`) has the keys
`labels[] {id, agency, valid, elements[] {ai, name, value, text}, findings[] {rule, severity, message}}`
and `summary {labels, errors, warnings}`, in this order.

## Label record format

A label record file (`.lbl`) is UTF-8 text. Lines that start with `#` are comments. Blank lines are ignored.
Keys are case sensitive. An unknown key gives exit code 2.

```
[label DEMO-LBL-001]
udi_hri = (01)02000000000015(17)281130(10)DEMO-LOT-1001(21)DEMO-SN-0001
udi_aidc = ]d201020000000000151728113010DEMO-LOT-1001<GS>21DEMO-SN-0001
printed_expiry = 2028-11-30
printed_lot = DEMO-LOT-1001
printed_serial = DEMO-SN-0001
```

Keys: `udi_hri`, `udi_aidc`, `printed_expiry`, `printed_mfg` (`YYYY-MM-DD`), `printed_lot`, `printed_serial`,
and the optional `agency` (`gs1`, `hibcc`, or `iccbba`). Without `agency`, the tool detects the agency from the
first characters: `(`, `]d2`, or `<FNC1>` means GS1; `+` means HIBCC; `=` or `&` means ICCBBA.
Any other start gives UDI001. The tool does not guess.

Payload notation: `]d2` is the GS1 DataMatrix symbology identifier, `<FNC1>` is the FNC1 character
(allowed only at the start), and `<GS>` or the byte 0x1D is the group separator.

## Rules

| ID | Severity | Fires when |
|---|---|---|
| UDI001 | error | Plain-text UDI cannot be parsed (no known agency start, unknown AI or flag, empty value) |
| UDI002 | error | GS1 payload cannot be parsed (unknown AI, value too long for AI 30 or 240, truncated fixed field, empty value) |
| UDI003 | error | No device identifier (GS1 AI 01, HIBCC primary, ICCBBA `=/`) |
| UDI004 | error | GS1 AI 01 not 14 digits or wrong check digit |
| UDI005 | error | A date is not a real date |
| UDI006 | error | Lot or serial too long or with a bad character (GS1: 20, set 82; HIBCC: 18, A-Z/0-9) |
| UDI007 | warning | GS1 AI 30 or 240 in the UDI |
| UDI008 | error | Plain text and payload hold different elements or values |
| UDI009 | warning | GS1 payload: trailing GS, GS after a fixed-length value, or a symbology identifier other than `]d2` |
| UDI010 | error | GS1 payload: `<FNC1>` anywhere but first, or no symbology identifier and no leading `<FNC1>` |
| UDI011 | warning | The DI is not the first element (GS1 and ICCBBA) |
| UDI012 | error | The same AI, flag, or data identifier appears twice |
| UDI013 | warning | GS1 GTIN in a restricted circulation range. Off with `--allow-restricted` |
| HIB001 | error | HIBCC check character wrong |
| HIB002 | error | HIBCC LIC, PCN, or unit of measure not valid |
| HIB003 | warning | HIBCC `$` or `$+` form (backward compatibility only) |
| ICB001 | error | ICCBBA field of the wrong length or with a character outside A-Z/0-9 |
| ICB002 | error | ICCBBA text that is not a known data identifier (`=)` and `&)` are out of scope) |
| LBL001 | error | A printed date is not `YYYY-MM-DD` |
| LBL002 | error | Printed date differs from the encoded date (month-only dates compare year and month) |
| LBL003 | error | The label prints a lot, serial, expiry, or mfg date, but the UDI has no matching element |
| LBL004 | warning | The UDI has a lot, serial, mfg, or expiry element, but the label prints no matching field |
| LBL005 | error | Printed lot or serial differs from the encoded one |
| LBL006 | error | The record has no `udi_hri` or no `udi_aidc` |

The original README has the full source column for each rule, the HIBCC flag table, the ICCBBA data identifier
table, and worked examples. All of them apply to this port without change.

## Design notes

- One `main` package in six files: `common.go` (types, dates, JSON string), `gs1.go`, `hibcc.go`, `iccbba.go`,
  `label.go` (record file and LBL rules), and `main.go` (commands and reports).
- Go idioms in place of Rust ones: `*string` and an `EncDate{Present, Date}` struct stand for `Option`;
  `parseHRI` gives `([]Element, *Finding)`; payload tokens are runes with two negative values for GS and FNC1;
  the sample file is embedded with `//go:embed` for the demo.
- `run(args, stderr)` gives `(stdout, exit code, error)`. `main` prints and exits; the tests call `run` directly,
  so no test starts a process.
- Each text form is read into elements `{AI, Value, Pos}`. Syntax findings belong to one text form. Content
  findings come from one form only (the plain text, unless only the payload reads). UDI008 compares the forms.
- The JSON report is written by hand (not `encoding/json`), so the key order and the escapes equal the original.
- Golden files: see `golden/README.md`. Tests are table-driven: `go test ./...`.

## Differences from the original

- Nothing in scope was left out: all commands (`check`, `parse`, `aidc`, `hri`, `demo`), all options, all 24 rule
  IDs, the text and JSON reports, and the exit codes are ported. The original has no HTML, SVG, or web output.
- Error text for an unreadable file comes from the Go runtime, so the words after `cannot read FILE:` differ.
  A file that is not valid UTF-8 gives `cannot read FILE: not valid UTF-8` (exit 2, the same as the original).
- The original is a Rust binary (`cargo run -- ...`); this port is `go run . ...` or a built `udicheck` binary.
- The tests are a new set in Go. They port the rule tests, unit tests, and command-line tests of the original,
  plus the golden tests.

## Limits

- HRI parentheses: a `(` in a value is read as data unless it is followed by 2 to 4 digits and `)`.
- The `.lbl` reader trims each value. A HIBCC check character that is a space is lost at the end of a line.
- The tool checks format only. It does not verify that a GTIN, LIC, or FIN belongs to the labeler.
- Dates are checked for being real calendar dates. The tool does not check whether a device is expired.
- Out of scope, as in the original: image decoding, barcode drawing, print grading, GUDID lookups, GS1 Digital
  Link URIs, HIBCC separate secondary symbols and other supplemental fields, ISBT 128 blood bag structures,
  keyboard check characters, and DIN content rules.

## No compliance claim

This tool does not make a label compliant and does not say that a label complies with any regulation.
It finds format and consistency problems for a human reviewer. A label review needs a qualified person and
your own quality system.

## References

The same editions as the original README:

- GS1 General Specifications, Release 26.0, January 2026: 3.4.1, 3.4.2, 3.4.7, 3.5.2, 7.8.4, 7.8.6, 7.11, 7.12, 2.1.1.8, 5.6.
- FDA "UDI Formats by FDA-Accredited Issuing Agency", Version 1.4, September 1, 2025: HIBCC and ICCBBA tables.
- ANSI/HIBC 2.6-2016; modulo 43 table and example from HIBCC "Mod-43 Check Character" (ANSI/HIBC 2.5-2015 Appendix B).
- ICCBBA ST-011 "Coding and Labeling of Medical Devices Using ISBT 128", Version 1.9.0, April 2024 (not read in full).
- 21 CFR 801.18, 801.40, 830.20 (eCFR as of 2026-11-25). FDA "Form and Content of the UDI", July 2021.
- ISO/IEC 16022 and ISO/IEC 15459: edition not verified.

## Data

All data is synthetic. GTINs use the restricted range `0200000000xxxx`, the HIBCC LIC is the public example
`A999`, and the ICCBBA FIN is the FDA example `A9999`. No real product, company, or person is named.

## License

MIT. See `LICENSE`.
