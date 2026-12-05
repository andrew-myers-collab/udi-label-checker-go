package main

// GS1: plain text "(01)...", payload text "]d2...", check digit, dates, and content rules.

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

type aiDef struct {
	code  string
	name  string
	fixed bool
	max   int
}

var gs1AIs = []aiDef{
	{"01", "GTIN", true, 14},
	{"11", "PROD DATE", true, 6},
	{"17", "EXPIRY", true, 6},
	{"10", "LOT", false, 20},
	{"21", "SERIAL", false, 20},
	{"30", "VAR. COUNT", false, 8},
	{"240", "ADDITIONAL ID", false, 30},
}

func lookupAI(code string) (aiDef, bool) {
	for _, d := range gs1AIs {
		if d.code == code {
			return d, true
		}
	}
	return aiDef{}, false
}

// inSet82 is the GS1 character set 82 (General Specifications 7.11).
func inSet82(r rune) bool {
	alnum := (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9')
	return alnum || strings.ContainsRune(`!"%&'()*+,-./:;<=>?_`, r)
}

// checkDigit uses weights 3,1,3,1... from the right. ok is false for a non-digit.
func checkDigit(body string) (digit int, ok bool) {
	rs := []rune(body)
	sum := 0
	for i := range rs {
		r := rs[len(rs)-1-i]
		if r < '0' || r > '9' {
			return 0, false
		}
		d := int(r - '0')
		if i%2 == 0 {
			d *= 3
		}
		sum += d
	}
	return (10 - sum%10) % 10, true
}

// gs1Date reads YYMMDD with the century rule. Day 00 means month only.
func gs1Date(v string, refYear int) *Date {
	if len(v) != 6 {
		return nil
	}
	n, ok := num(v)
	if !ok {
		return nil
	}
	return makeDate(gs1Year(n/10000, refYear), n/100%100, n%100, true)
}

// parseHRI reads "(01)...(17)..." text. It gives the elements or one UDI001 finding.
func parseHRI(s string) ([]Element, *Finding) {
	fail := func(msg string) ([]Element, *Finding) {
		f := newFinding("UDI001", msg)
		return nil, &f
	}
	if !strings.HasPrefix(s, "(") {
		return fail("GS1 plain text must start with '(' and an AI")
	}
	var out []Element
	for i := 0; i < len(s); {
		k := strings.IndexByte(s[i:], ')')
		if k < 0 {
			return fail(fmt.Sprintf("no ')' after position %d", i))
		}
		closing := i + k
		ai := s[i+1 : closing]
		if _, ok := lookupAI(ai); !ok {
			return fail(fmt.Sprintf("unknown AI (%s)", ai))
		}
		end := nextAIStart(s, closing+1)
		value := s[closing+1 : end]
		if value == "" {
			return fail(fmt.Sprintf("empty value for AI (%s)", ai))
		}
		out = append(out, Element{AI: ai, Value: value, Pos: i})
		i = end
	}
	return out, nil
}

// nextAIStart finds the next "(" that opens an AI: "(" + 2 to 4 digits + ")".
func nextAIStart(s string, from int) int {
	for k := from; k < len(s); k++ {
		if s[k] != '(' {
			continue
		}
		d := 0
		for k+1+d < len(s) && isDigit(s[k+1+d]) {
			d++
		}
		if d >= 2 && d <= 4 && k+1+d < len(s) && s[k+1+d] == ')' {
			return k
		}
	}
	return len(s)
}

// Payload tokens are runes; these two negative values mark GS and FNC1.
const (
	tokGS   rune = -1
	tokFNC1 rune = -2
)

// tokens splits payload text into characters, GS (<GS> or byte 0x1D), and <FNC1>.
func tokens(s string) []rune {
	var out []rune
	for s != "" {
		switch {
		case strings.HasPrefix(s, "<GS>"):
			out, s = append(out, tokGS), s[4:]
		case strings.HasPrefix(s, "<FNC1>"):
			out, s = append(out, tokFNC1), s[6:]
		default:
			r, n := utf8.DecodeRuneInString(s)
			if r == 0x1d {
				r = tokGS
			}
			out, s = append(out, r), s[n:]
		}
	}
	return out
}

// textAt gives up to n tokens from i as text; GS and FNC1 become 0x1D.
func textAt(t []rune, i, n int) string {
	var b strings.Builder
	for j := i; j < i+n && j < len(t); j++ {
		if t[j] < 0 {
			b.WriteRune(0x1d)
		} else {
			b.WriteRune(t[j])
		}
	}
	return b.String()
}

// parseAIDC reads payload text. Syntax findings go to Parse; OK is false after UDI002.
func parseAIDC(s string) Analysis {
	var a Analysis
	add := func(rule, msg string) { a.Parse = append(a.Parse, newFinding(rule, msg)) }
	t := tokens(strings.TrimSpace(s))
	i, startOK := 0, false
	if len(t) > 0 && t[0] == ']' {
		if id := textAt(t, 0, 3); id != "]d2" {
			add("UDI009", fmt.Sprintf("symbology identifier '%s' is not ]d2", id))
		}
		i, startOK = min(len(t), 3), true
	}
	if i < len(t) && t[i] == tokFNC1 {
		i, startOK = i+1, true
	}
	if !startOK {
		add("UDI010", "payload has no ]d2 and no leading <FNC1>")
	}
	for i < len(t) {
		switch t[i] {
		case tokFNC1:
			add("UDI010", fmt.Sprintf("<FNC1> at payload position %d; only a leading <FNC1> is allowed", i))
			i++
			continue
		case tokGS:
			what := "extra GS"
			if i+1 == len(t) {
				what = "trailing GS"
			}
			add("UDI009", fmt.Sprintf("%s at payload position %d", what, i))
			i++
			continue
		}
		pos := i
		def, ok := lookupAI(textAt(t, i, 2))
		if !ok {
			def, ok = lookupAI(textAt(t, i, 3))
		}
		if !ok {
			add("UDI002", fmt.Sprintf("unknown AI at payload position %d", pos))
			return a
		}
		i += len(def.code)
		run := i
		for run < len(t) && t[run] >= 0 {
			run++
		}
		chars := t[i:run]
		if def.fixed && len(chars) < def.max {
			add("UDI002", fmt.Sprintf("AI (%s) value is truncated: %d of %d characters", def.code, len(chars), def.max))
			return a
		}
		take := len(chars)
		if def.fixed {
			take = def.max
		}
		if take == 0 {
			add("UDI002", fmt.Sprintf("empty value for AI (%s)", def.code))
			return a
		}
		// Lot and serial length is UDI006, checked with the content rules.
		if !def.fixed && def.code != "10" && def.code != "21" && take > def.max {
			add("UDI002", fmt.Sprintf("AI (%s) value is too long: %d characters, maximum %d", def.code, take, def.max))
			return a
		}
		a.Elements = append(a.Elements, Element{AI: def.code, Value: string(chars[:take]), Pos: pos})
		i += take
		if i < len(t) && t[i] == tokGS {
			if def.fixed {
				add("UDI009", fmt.Sprintf("GS after fixed-length AI (%s)", def.code))
			} else if i+1 == len(t) {
				add("UDI009", fmt.Sprintf("trailing GS after AI (%s)", def.code))
			}
			i++
		}
	}
	a.OK = true
	return a
}

// analyzeGS1 reads one GS1 text form and applies the content rules when it parses.
func analyzeGS1(s string, payload bool, o Opts) Analysis {
	s = strings.TrimSpace(s)
	payload = payload || strings.HasPrefix(s, "]") || strings.HasPrefix(s, "<FNC1>")
	var a Analysis
	if payload {
		a = parseAIDC(s)
	} else if els, f := parseHRI(s); f != nil {
		a.Parse = []Finding{*f}
	} else {
		a.Elements, a.OK = els, true
	}
	if a.OK {
		a.Fields, a.Content = checkGS1(a.Elements, o)
	}
	return a
}

// checkGS1 applies the content rules and gives the label-relevant fields.
func checkGS1(els []Element, o Opts) (Fields, []Finding) {
	var f Fields
	var out []Finding
	di := -1
	for k, e := range els {
		if e.AI == "01" {
			di = k
			break
		}
	}
	switch {
	case di < 0:
		out = append(out, newFinding("UDI003", "no device identifier (AI 01)"))
	case di > 0:
		out = append(out, newFinding("UDI011", fmt.Sprintf("AI 01 is element %d of %d, not the first", di+1, len(els))))
	}
	out = append(out, dupCheck(els)...)
	for _, e := range els {
		ai, v := e.AI, e.Value
		switch ai {
		case "01":
			out = append(out, checkGTIN(v, o.AllowRestricted)...)
		case "11", "17":
			d := gs1Date(v, o.RefYear)
			if d == nil {
				out = append(out, newFinding("UDI005", fmt.Sprintf("AI (%s) value '%s' is not a real YYMMDD date", ai, v)))
			}
			if ai == "17" {
				setDate(&f.Expiry, d)
			} else {
				setDate(&f.Mfg, d)
			}
		case "10", "21":
			if why := badText(v, 20, inSet82); why != "" {
				out = append(out, newFinding("UDI006", fmt.Sprintf("AI (%s) %s (GS1: 20, set 82)", ai, why)))
			}
			if ai == "10" {
				setText(&f.Lot, v)
			} else {
				setText(&f.Serial, v)
			}
		default:
			out = append(out, newFinding("UDI007", fmt.Sprintf("AI (%s) is not a UDI production identifier", ai)))
		}
	}
	return f, out
}

func checkGTIN(v string, allowRestricted bool) []Finding {
	if len(v) != 14 || !allDigits(v) {
		return []Finding{newFinding("UDI004", fmt.Sprintf("GTIN '%s' is not 14 digits", v))}
	}
	var out []Finding
	expected, _ := checkDigit(v[:13])
	if actual := int(v[13] - '0'); actual != expected {
		out = append(out, newFinding("UDI004", fmt.Sprintf("GTIN %s has check digit %d, expected %d", v, actual, expected)))
	}
	if r := v[1:]; !allowRestricted && (strings.HasPrefix(r, "02") || strings.HasPrefix(r, "2")) {
		out = append(out, newFinding("UDI013", fmt.Sprintf("GTIN %s is in a restricted circulation range", v)))
	}
	return out
}

// buildAIDC writes ]d2, then the elements, with <GS> after each variable value that is not last.
func buildAIDC(els []Element) string {
	var b strings.Builder
	b.WriteString("]d2")
	for k, e := range els {
		b.WriteString(e.AI + e.Value)
		if d, ok := lookupAI(e.AI); !(ok && d.fixed) && k+1 < len(els) {
			b.WriteString("<GS>")
		}
	}
	return b.String()
}

// buildHRI writes AI 01 first, then the other elements in input order.
func buildHRI(els []Element) string {
	var first, rest strings.Builder
	for _, e := range els {
		w := &rest
		if e.AI == "01" {
			w = &first
		}
		fmt.Fprintf(w, "(%s)%s", e.AI, e.Value)
	}
	return first.String() + rest.String()
}

func describeGS1(e Element) (string, string) {
	name := "UNKNOWN"
	if d, ok := lookupAI(e.AI); ok {
		name = d.name
	}
	return name, fmt.Sprintf("(%s)%s", e.AI, e.Value)
}
