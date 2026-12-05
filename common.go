package main

// Shared types, date helpers, and small checks for all three agencies.

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Element is one data element of a UDI. For HIBCC and ICCBBA, AI holds the flag or data identifier.
type Element struct {
	AI    string
	Value string
	Pos   int
}

// Finding is one rule result.
type Finding struct {
	Rule    string
	Message string
}

func newFinding(rule, msg string) Finding { return Finding{Rule: rule, Message: msg} }

// Severity gives "warning" for the warning rules and "error" for all other rules.
func (f Finding) Severity() string {
	switch f.Rule {
	case "UDI007", "UDI009", "UDI011", "UDI013", "HIB003", "LBL004":
		return "warning"
	}
	return "error"
}

// IsError is true for error findings.
func (f Finding) IsError() bool { return f.Severity() == "error" }

func anyError(fs []Finding) bool {
	for _, f := range fs {
		if f.IsError() {
			return true
		}
	}
	return false
}

// Agency is an issuing agency name: gs1, hibcc, or iccbba.
type Agency string

const (
	GS1    Agency = "gs1"
	HIBCC  Agency = "hibcc"
	ICCBBA Agency = "iccbba"
)

func agencyFromName(s string) (Agency, bool) {
	switch Agency(s) {
	case GS1, HIBCC, ICCBBA:
		return Agency(s), true
	}
	return "", false
}

// detectAgency reads the first characters. It does not guess when they are unknown.
func detectAgency(s string) (Agency, bool) {
	s = strings.TrimLeftFunc(s, unicode.IsSpace)
	switch {
	case strings.HasPrefix(s, "("), strings.HasPrefix(s, "]d2"), strings.HasPrefix(s, "<FNC1>"):
		return GS1, true
	case strings.HasPrefix(s, "+"):
		return HIBCC, true
	case strings.HasPrefix(s, "="), strings.HasPrefix(s, "&"):
		return ICCBBA, true
	}
	return "", false
}

// Opts holds the check options.
type Opts struct {
	RefYear         int
	AllowRestricted bool
}

// Date is a calendar date. Day 0 means "month only".
type Date struct{ Y, M, D int }

// ISO gives YYYY-MM-DD, or YYYY-MM for a month-only date.
func (d Date) ISO() string {
	if d.D == 0 {
		return fmt.Sprintf("%04d-%02d", d.Y, d.M)
	}
	return fmt.Sprintf("%04d-%02d-%02d", d.Y, d.M, d.D)
}

// EncDate is a date element of a UDI. Present says the element exists;
// Date is nil when the encoded value is not a real date.
type EncDate struct {
	Present bool
	Date    *Date
}

// Fields are the label-relevant values in a UDI. A nil lot or serial means "no element".
type Fields struct {
	Expiry, Mfg EncDate
	Lot, Serial *string
}

// Analysis is the result of reading one UDI text form.
type Analysis struct {
	Elements []Element
	Parse    []Finding // syntax findings of this text form only
	Content  []Finding // findings about the data content
	Fields   Fields
	OK       bool // all elements were read
}

// The first value wins when an element repeats.
func setDate(slot *EncDate, d *Date) {
	if !slot.Present {
		*slot = EncDate{Present: true, Date: d}
	}
}

func setText(slot **string, v string) {
	if *slot == nil {
		*slot = &v
	}
}

func isDigit(b byte) bool { return b >= '0' && b <= '9' }

func allDigits(s string) bool {
	for i := 0; i < len(s); i++ {
		if !isDigit(s[i]) {
			return false
		}
	}
	return true
}

// num parses a non-empty string of ASCII digits.
func num(s string) (int, bool) {
	if s == "" || !allDigits(s) {
		return 0, false
	}
	n, err := strconv.ParseUint(s, 10, 32)
	return int(n), err == nil
}

func upperAlnum(r rune) bool { return (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') }

func allRunes(s string, ok func(rune) bool) bool {
	for _, r := range s {
		if !ok(r) {
			return false
		}
	}
	return true
}

func isASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= 0x80 {
			return false
		}
	}
	return true
}

// badText describes a lot or serial problem. It gives "" for a good value.
func badText(v string, max int, ok func(rune) bool) string {
	if n := utf8.RuneCountInString(v); n > max {
		return fmt.Sprintf("'%s' has %d characters, maximum %d", v, n, max)
	}
	for _, r := range v {
		if !ok(r) {
			return fmt.Sprintf("'%s' has the bad character '%c'", v, r)
		}
	}
	return ""
}

// dupCheck reports each identifier that appears more than once (UDI012), in order of the second use.
func dupCheck(els []Element) []Finding {
	var out []Finding
	count := map[string]int{}
	for _, e := range els {
		count[e.AI]++
		if count[e.AI] == 2 {
			out = append(out, newFinding("UDI012", e.AI+" appears more than once"))
		}
	}
	return out
}

func isLeap(y int) bool { return (y%4 == 0 && y%100 != 0) || y%400 == 0 }

func daysInMonth(y, m int) int {
	switch m {
	case 1, 3, 5, 7, 8, 10, 12:
		return 31
	case 4, 6, 9, 11:
		return 30
	case 2:
		if isLeap(y) {
			return 29
		}
		return 28
	}
	return 0
}

// makeDate gives a real date or nil. Day 0 is accepted only when day0OK is true.
func makeDate(y, m, d int, day0OK bool) *Date {
	if m < 1 || m > 12 {
		return nil
	}
	if d == 0 && !day0OK || d > daysInMonth(y, m) {
		return nil
	}
	return &Date{y, m, d}
}

// fromJulian turns a day of year (1..365 or 366) into a date.
func fromJulian(y, jjj int) *Date {
	n := 365
	if isLeap(y) {
		n = 366
	}
	if jjj < 1 || jjj > n {
		return nil
	}
	for m := 1; m <= 12; m++ {
		if dim := daysInMonth(y, m); jjj > dim {
			jjj -= dim
		} else {
			return &Date{y, m, jjj}
		}
	}
	return nil
}

// gs1Year applies the GS1 century rule (General Specifications 7.12).
func gs1Year(yy, refYear int) int {
	century := refYear - refYear%100
	switch d := yy - refYear%100; {
	case d >= 51 && d <= 99:
		return century - 100 + yy
	case d >= -99 && d <= -50:
		return century + 100 + yy
	}
	return century + yy
}

// parseISO reads a strict YYYY-MM-DD date.
func parseISO(s string) *Date {
	if len(s) != 10 || s[4] != '-' || s[7] != '-' {
		return nil
	}
	y, ok1 := num(s[0:4])
	m, ok2 := num(s[5:7])
	d, ok3 := num(s[8:10])
	if !ok1 || !ok2 || !ok3 {
		return nil
	}
	return makeDate(y, m, d, false)
}

// sameDate compares year and month only when the encoded date is month only.
func sameDate(printed, encoded Date) bool {
	return printed.Y == encoded.Y && printed.M == encoded.M && (encoded.D == 0 || printed.D == encoded.D)
}

// jsonStr writes a JSON string. Only quote, backslash, and control characters are escaped.
func jsonStr(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		switch {
		case r == '"':
			b.WriteString(`\"`)
		case r == '\\':
			b.WriteString(`\\`)
		case r == '\n':
			b.WriteString(`\n`)
		case r < 0x20:
			fmt.Fprintf(&b, `\u%04x`, r)
		default:
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
	return b.String()
}
