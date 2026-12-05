package main

// HIBCC: primary structure, combined primary/secondary string, supplements, modulo 43 check.

import (
	"fmt"
	"strconv"
	"strings"
)

const mod43Set = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZ-. $/+%"

// Longest first, so "$$+3" wins over "$$+" and "$$".
var hibccFlags = []string{
	"$$+2", "$$+3", "$$+4", "$$+5", "$$+6", "$$+7", "$$+", "$$2", "$$3", "$$4", "$$5", "$$6", "$$7", "$$",
	"$+", "$", "16D", "14D", "S",
}

// mod43 gives the check character over all given characters (the leading '+' too).
// ok is false when a character is outside the modulo 43 set.
func mod43(data string) (byte, bool) {
	sum := 0
	for _, r := range data {
		k := strings.IndexRune(mod43Set, r)
		if k < 0 {
			return 0, false
		}
		sum += k
	}
	return mod43Set[sum%43], true
}

// hibccDateLen gives the length of the date after a flag (0 = no date).
func hibccDateLen(flag string) int {
	switch flag {
	case "$$", "$$+":
		return 4
	case "$$2", "$$+2", "$$3", "$$+3":
		return 6
	case "$$4", "$$+4", "16D", "14D":
		return 8
	case "$$5", "$$+5":
		return 5
	case "$$6", "$$+6":
		return 7
	}
	return 0
}

// splitSegment splits the data after a flag into date text and lot or serial.
func splitSegment(flag, data string) (string, string) {
	if flag == "16D" || flag == "14D" {
		return data, ""
	}
	n := min(hibccDateLen(flag), len(data))
	return data[:n], data[n:]
}

// hibccDate reads a date by flag. Two-digit years mean 20YY.
func hibccDate(flag, d string) *Date {
	if len(d) != hibccDateLen(flag) || !allDigits(d) {
		return nil
	}
	v := func(a, b int) int {
		n, err := strconv.Atoi(d[a:b])
		if err != nil {
			return 99
		}
		return n
	}
	year := func(a int) int { return 2000 + v(a, a+2) }
	hourOK := func(a int) bool { return v(a, a+2) <= 23 }
	keepIf := func(d *Date, ok bool) *Date {
		if !ok {
			return nil
		}
		return d
	}
	switch flag {
	case "$$", "$$+":
		return makeDate(year(2), v(0, 2), 0, true)
	case "$$2", "$$+2":
		return makeDate(year(4), v(0, 2), v(2, 4), false)
	case "$$3", "$$+3":
		return makeDate(year(0), v(2, 4), v(4, 6), false)
	case "$$4", "$$+4":
		return keepIf(makeDate(year(0), v(2, 4), v(4, 6), false), hourOK(6))
	case "$$5", "$$+5":
		return fromJulian(year(0), v(2, 5))
	case "$$6", "$$+6":
		return keepIf(fromJulian(year(0), v(2, 5)), hourOK(5))
	case "16D", "14D":
		return makeDate(v(0, 4), v(4, 6), v(6, 8), false)
	}
	return nil
}

// isSerialFlag is true for the serial forms ("+" flags and the /S supplement).
func isSerialFlag(flag string) bool { return strings.Contains(flag, "+") || flag == "S" }

// analyzeHIBCC reads a HIBCC data string. The plain text and payload hold the same string.
func analyzeHIBCC(s string) Analysis {
	// No trim here: the check character can be a space.
	var a Analysis
	if !isASCII(s) || !strings.HasPrefix(s, "+") || len(s) < 3 {
		a.Content = append(a.Content, newFinding("UDI001", "HIBCC data must be ASCII, start with '+', and end with a check character"))
		return a
	}
	data, check := s[:len(s)-1], s[len(s)-1]
	if exp, ok := mod43(data); !ok {
		a.Content = append(a.Content, newFinding("HIB001", "a character is outside the modulo 43 set; no check character"))
	} else if exp != check {
		a.Content = append(a.Content, newFinding("HIB001", fmt.Sprintf("check character is '%c', expected '%c'", check, exp)))
	}
	pos, ok := 1, true
	hasPrimary := false
	for k, seg := range strings.Split(data[1:], "/") {
		switch {
		case k == 0 && seg == "":
		case k == 0 && !strings.HasPrefix(seg, "$"):
			a.Content = append(a.Content, checkPrimary(seg)...)
			a.Elements = append(a.Elements, Element{AI: "+", Value: seg, Pos: pos})
			hasPrimary = true
		default:
			if !a.segment(seg, pos) {
				ok = false
			}
		}
		pos += len(seg) + 1
	}
	if !hasPrimary {
		a.Content = append(a.Content, newFinding("UDI003", "no HIBCC primary data (LIC, PCN, unit of measure)"))
	}
	a.Content = append(a.Content, dupCheck(a.Elements)...)
	a.OK = ok
	return a
}

func checkPrimary(p string) []Finding {
	var out []Finding
	n := len(p)
	licOK := n >= 4 && p[0] >= 'A' && p[0] <= 'Z' && allRunes(p[1:4], upperAlnum)
	if !licOK {
		out = append(out, newFinding("HIB002", fmt.Sprintf("LIC in '%s' must be A-Z, then 3 A-Z/0-9", p)))
	}
	pcn := ""
	if n >= 6 {
		pcn = p[4 : n-1]
	}
	if pcn == "" || len(pcn) > 18 || !allRunes(pcn, upperAlnum) {
		out = append(out, newFinding("HIB002", fmt.Sprintf("PCN '%s' must be 1-18 A-Z/0-9", pcn)))
	}
	if n < 6 || !isDigit(p[n-1]) {
		out = append(out, newFinding("HIB002", fmt.Sprintf("unit of measure (last character of '%s') must be a digit", p)))
	}
	return out
}

// segment reads one secondary or supplement segment. It gives false when the segment cannot be read.
func (a *Analysis) segment(seg string, pos int) bool {
	add := func(rule, msg string) { a.Content = append(a.Content, newFinding(rule, msg)) }
	flag := ""
	for _, f := range hibccFlags {
		if strings.HasPrefix(seg, f) {
			flag = f
			break
		}
	}
	if flag == "" {
		add("UDI001", fmt.Sprintf("unknown HIBCC flag or supplement '%s'", seg))
		return false
	}
	data := seg[len(flag):]
	dateTxt, id := splitSegment(flag, data)
	if flag == "$" || flag == "$+" {
		add("HIB003", fmt.Sprintf("'%s' form is listed for backward compatibility only", flag))
	}
	if hibccDateLen(flag) > 0 {
		d := hibccDate(flag, dateTxt)
		if d == nil {
			add("UDI005", fmt.Sprintf("%s date '%s' is not a real date", flag, dateTxt))
		}
		if flag == "16D" {
			setDate(&a.Fields.Mfg, d)
		} else {
			setDate(&a.Fields.Expiry, d)
		}
	}
	if flag != "16D" && flag != "14D" {
		if id == "" {
			add("UDI001", fmt.Sprintf("empty lot or serial after '%s'", flag))
			return false
		}
		if why := badText(id, 18, upperAlnum); why != "" {
			add("UDI006", fmt.Sprintf("%s %s (HIBCC: 18, A-Z/0-9)", flag, why))
		}
		if isSerialFlag(flag) {
			setText(&a.Fields.Serial, id)
		} else {
			setText(&a.Fields.Lot, id)
		}
	}
	ai := flag
	if !strings.HasPrefix(flag, "$") {
		ai = "/" + flag // a supplement
	}
	a.Elements = append(a.Elements, Element{AI: ai, Value: data, Pos: pos})
	return true
}

func describeHIBCC(e Element) (string, string) {
	v := e.Value
	if e.AI == "+" {
		if n := len(v); n >= 6 {
			return "PRIMARY DI", fmt.Sprintf("LIC %s PCN %s unit of measure %s", v[:4], v[4:n-1], v[n-1:])
		}
		return "PRIMARY DI", v
	}
	flag := strings.TrimLeft(e.AI, "/")
	dateTxt, id := splitSegment(flag, v)
	date := fmt.Sprintf("'%s' (not a real date)", dateTxt)
	if d := hibccDate(flag, dateTxt); d != nil {
		date = d.ISO()
	}
	serial := isSerialFlag(flag)
	switch {
	case flag == "16D":
		return "MFG DATE", date
	case flag == "14D":
		return "EXPIRY", date
	case hibccDateLen(flag) > 0 && serial:
		return "EXPIRY + SERIAL", fmt.Sprintf("expiry %s, serial %s", date, id)
	case hibccDateLen(flag) > 0:
		return "EXPIRY + LOT", fmt.Sprintf("expiry %s, lot %s", date, id)
	case serial:
		return "SERIAL", id
	}
	return "LOT", id
}
