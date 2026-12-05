package main

// ICCBBA (ISBT 128 for medical devices): fixed-length data structures after each data identifier.

import (
	"fmt"
	"strings"
)

type iccbbaID struct {
	di   string
	name string
	size int
}

// The DIN ("=" + A-Z/0-9) is handled apart.
var iccbbaIDs = []iccbbaID{
	{"&,1", "LOT", 18},
	{"=/", "DI", 16},
	{"=,", "SERIAL", 6},
	{"=>", "EXPIRY", 6},
	{"=}", "MFG DATE", 6},
}

// julian reads YYYJJJ: year 2000 + YYY, day of year JJJ.
func julian(v string) *Date {
	if len(v) != 6 {
		return nil
	}
	n, ok := num(v)
	if !ok {
		return nil
	}
	return fromJulian(2000+n/1000, n%1000)
}

// analyzeICCBBA reads an ICCBBA data string. Spaces in the plain-text form are ignored.
func analyzeICCBBA(s string, payload bool) Analysis {
	var a Analysis
	add := func(rule, msg string) { a.Content = append(a.Content, newFinding(rule, msg)) }
	text := strings.ReplaceAll(s, " ", "")
	if payload {
		text = strings.TrimSpace(s)
	}
	if text == "" || !isASCII(text) {
		add("ICB001", "ICCBBA data must be ASCII and not empty")
		return a
	}
	for i := 0; i < len(text); {
		rest := text[i:]
		var id iccbbaID
		switch {
		case strings.HasPrefix(rest, "=)") || strings.HasPrefix(rest, "&)"):
			add("ICB002", fmt.Sprintf("'%s' is an ISBT 128 blood bag structure (out of scope)", rest[:2]))
			return a
		case findICCBBA(rest, &id):
		case rest[0] == '=' && len(rest) > 1 && upperAlnum(rune(rest[1])):
			id = iccbbaID{"=", "DIN", 15}
		default:
			add("ICB002", fmt.Sprintf("'%s' does not start with a known data identifier", rest))
			return a
		}
		start := i + len(id.di)
		end := len(text)
		if k := strings.IndexAny(text[start:], "=&"); k >= 0 {
			end = start + k
		}
		value := text[start:end]
		isDate := id.di == "=>" || id.di == "=}"
		if len(value) != id.size || !allRunes(value, upperAlnum) {
			add("ICB001", fmt.Sprintf("%s %s '%s' must be %d characters A-Z/0-9", id.di, id.name, value, id.size))
		} else if isDate && julian(value) == nil {
			add("UDI005", fmt.Sprintf("%s %s '%s' is not a real YYYJJJ date", id.di, id.name, value))
		}
		switch id.di {
		case "=>":
			setDate(&a.Fields.Expiry, julian(value))
		case "=}":
			setDate(&a.Fields.Mfg, julian(value))
		case "&,1":
			setText(&a.Fields.Lot, value)
		case "=,":
			setText(&a.Fields.Serial, value)
		}
		a.Elements = append(a.Elements, Element{AI: id.di, Value: value, Pos: i})
		i = end
	}
	di := -1
	for k, e := range a.Elements {
		if e.AI == "=/" {
			di = k
			break
		}
	}
	switch {
	case di < 0:
		add("UDI003", "no device identifier (=/)")
	case di > 0:
		add("UDI011", fmt.Sprintf("=/ DI is element %d of %d, not the first", di+1, len(a.Elements)))
	}
	a.Content = append(a.Content, dupCheck(a.Elements)...)
	a.OK = true
	return a
}

// findICCBBA sets id to the known data identifier at the start of rest.
func findICCBBA(rest string, id *iccbbaID) bool {
	for _, x := range iccbbaIDs {
		if strings.HasPrefix(rest, x.di) {
			*id = x
			return true
		}
	}
	return false
}

func describeICCBBA(e Element) (string, string) {
	name := "DIN"
	for _, x := range iccbbaIDs {
		if x.di == e.AI {
			name = x.name
		}
	}
	if e.AI == "=>" || e.AI == "=}" {
		if d := julian(e.Value); d != nil {
			return name, d.ISO()
		}
		return name, fmt.Sprintf("'%s' (not a real date)", e.Value)
	}
	return name, e.Value
}
