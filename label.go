package main

// Label record files (.lbl) and the label cross-checks (LBL rules).

import (
	"fmt"
	"slices"
	"sort"
	"strings"
)

// Record is one [label ID] block. A nil field means "key not in the record".
type Record struct {
	ID                                                                            string
	Agency, UDIHRI, UDIAIDC, PrintedExpiry, PrintedMfg, PrintedLot, PrintedSerial *string
}

// Outcome is the check result of one record.
type Outcome struct {
	ID       string
	Agency   Agency // "" when unknown
	Elements []Element
	Findings []Finding
}

func (r *Record) slot(key string) (**string, bool) {
	switch key {
	case "agency":
		return &r.Agency, true
	case "udi_hri":
		return &r.UDIHRI, true
	case "udi_aidc":
		return &r.UDIAIDC, true
	case "printed_expiry":
		return &r.PrintedExpiry, true
	case "printed_mfg":
		return &r.PrintedMfg, true
	case "printed_lot":
		return &r.PrintedLot, true
	case "printed_serial":
		return &r.PrintedSerial, true
	}
	return nil, false
}

// parseFile reads a label record file. An error here is a usage error (exit 2).
func parseFile(text string) ([]*Record, error) {
	text = strings.TrimPrefix(text, string(rune(0xFEFF)))
	var recs []*Record
	for n, raw := range strings.Split(text, "\n") {
		ln := n + 1
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if rest, ok := strings.CutPrefix(line, "[label "); ok {
			id := ""
			if body, ok := strings.CutSuffix(rest, "]"); ok {
				id = strings.TrimSpace(body)
			}
			if id == "" {
				return nil, fmt.Errorf("line %d: bad label header '%s'", ln, line)
			}
			recs = append(recs, &Record{ID: id})
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			return nil, fmt.Errorf("line %d: expected 'key = value' or '[label ID]'", ln)
		}
		if len(recs) == 0 {
			return nil, fmt.Errorf("line %d: key before the first [label ID] header", ln)
		}
		key = strings.TrimSpace(key)
		slot, known := recs[len(recs)-1].slot(key)
		if !known {
			return nil, fmt.Errorf("line %d: unknown key '%s'", ln, key)
		}
		if *slot != nil {
			return nil, fmt.Errorf("line %d: duplicate key '%s'", ln, key)
		}
		value = strings.TrimSpace(value)
		if _, ok := agencyFromName(value); key == "agency" && !ok {
			return nil, fmt.Errorf("line %d: agency must be gs1, hibcc, or iccbba", ln)
		}
		*slot = &value
	}
	return recs, nil
}

func analyze(ag Agency, s string, payload bool, o Opts) Analysis {
	switch ag {
	case HIBCC:
		return analyzeHIBCC(s)
	case ICCBBA:
		return analyzeICCBBA(s, payload)
	}
	return analyzeGS1(s, payload, o)
}

func describe(ag Agency, e Element) (string, string) {
	switch ag {
	case HIBCC:
		return describeHIBCC(e)
	case ICCBBA:
		return describeICCBBA(e)
	}
	return describeGS1(e)
}

func checkRecord(r *Record, o Opts) Outcome {
	out := Outcome{ID: r.ID}
	add := func(rule, msg string) { out.Findings = append(out.Findings, newFinding(rule, msg)) }
	if r.UDIHRI == nil {
		add("LBL006", "no udi_hri: the label needs the plain-text UDI (21 CFR 801.40(a))")
	}
	if r.UDIAIDC == nil {
		add("LBL006", "no udi_aidc: the label needs the AIDC (barcode) UDI (21 CFR 801.40(a))")
	}
	var ag Agency
	var known bool
	switch {
	case r.Agency != nil:
		ag, known = agencyFromName(*r.Agency)
	case r.UDIHRI != nil:
		ag, known = detectAgency(*r.UDIHRI)
	case r.UDIAIDC != nil:
		ag, known = detectAgency(*r.UDIAIDC)
	}
	if !known {
		if r.UDIHRI != nil || r.UDIAIDC != nil {
			add("UDI001", "unknown issuing agency format")
		}
		return out
	}
	out.Agency = ag
	var hri, aidc *Analysis
	if r.UDIHRI != nil {
		a := analyze(ag, *r.UDIHRI, false, o)
		hri = &a
	}
	if r.UDIAIDC != nil {
		a := analyze(ag, *r.UDIAIDC, true, o)
		aidc = &a
	}
	for _, a := range []*Analysis{hri, aidc} {
		if a != nil {
			out.Findings = append(out.Findings, a.Parse...)
		}
	}
	// Content rules come from one form only: the plain text, unless only the payload reads.
	primary := aidc
	if hri != nil && (aidc == nil || hri.OK || !aidc.OK) {
		primary = hri
	}
	if primary == nil {
		return out
	}
	out.Findings = append(out.Findings, primary.Content...)
	out.Elements = primary.Elements
	if hri != nil && aidc != nil && hri.OK && aidc.OK {
		out.Findings = append(out.Findings, compareForms(hri.Elements, aidc.Elements)...)
	}
	if primary.OK {
		out.Findings = append(out.Findings, labelChecks(r, primary.Fields)...)
	}
	return out
}

func sortedValues(els []Element, ai string) []string {
	var v []string
	for _, e := range els {
		if e.AI == ai {
			v = append(v, e.Value)
		}
	}
	sort.Strings(v)
	return v
}

// compareForms gives one UDI008 that lists each element or value that differs. Order is not compared.
func compareForms(h, p []Element) []Finding {
	var ais []string
	seen := map[string]bool{}
	for _, e := range append(append([]Element{}, h...), p...) {
		if !seen[e.AI] {
			seen[e.AI] = true
			ais = append(ais, e.AI)
		}
	}
	var diffs []string
	for _, ai := range ais {
		hv, pv := sortedValues(h, ai), sortedValues(p, ai)
		ht, pt := strings.Join(hv, "|"), strings.Join(pv, "|")
		switch {
		case slices.Equal(hv, pv):
		case len(pv) == 0:
			diffs = append(diffs, ai+" in plain text only")
		case len(hv) == 0:
			diffs = append(diffs, ai+" in payload only")
		default:
			diffs = append(diffs, fmt.Sprintf("%s plain text '%s', payload '%s'", ai, ht, pt))
		}
	}
	if len(diffs) == 0 {
		return nil
	}
	return []Finding{newFinding("UDI008", strings.Join(diffs, "; "))}
}

func labelChecks(r *Record, f Fields) []Finding {
	var out []Finding
	out = append(out, dateCheck("printed_expiry", "expiry", r.PrintedExpiry, f.Expiry)...)
	out = append(out, dateCheck("printed_mfg", "manufacturing date", r.PrintedMfg, f.Mfg)...)
	out = append(out, textCheck("printed_lot", "lot", r.PrintedLot, f.Lot)...)
	out = append(out, textCheck("printed_serial", "serial", r.PrintedSerial, f.Serial)...)
	return out
}

func dateCheck(key, what string, printed *string, enc EncDate) []Finding {
	if printed == nil {
		if enc.Present {
			return []Finding{newFinding("LBL004", fmt.Sprintf("the UDI has a %s element, but the label prints no %s", what, key))}
		}
		return nil
	}
	pd := parseISO(*printed)
	switch {
	case pd == nil:
		return []Finding{newFinding("LBL001", fmt.Sprintf("%s '%s' is not a real YYYY-MM-DD date (21 CFR 801.18)", key, *printed))}
	case !enc.Present:
		return []Finding{newFinding("LBL003", fmt.Sprintf("%s is printed, but the UDI has no %s element (21 CFR 801.40(b))", key, what))}
	case enc.Date != nil && !sameDate(*pd, *enc.Date):
		return []Finding{newFinding("LBL002", fmt.Sprintf("%s %s differs from the encoded %s %s", key, pd.ISO(), what, enc.Date.ISO()))}
	}
	return nil
}

func textCheck(key, what string, printed, enc *string) []Finding {
	switch {
	case printed == nil && enc != nil:
		return []Finding{newFinding("LBL004", fmt.Sprintf("the UDI has a %s element, but the label prints no %s", what, key))}
	case printed != nil && enc == nil:
		return []Finding{newFinding("LBL003", fmt.Sprintf("%s is printed, but the UDI has no %s element (21 CFR 801.40(b))", key, what))}
	case printed != nil && *printed != *enc:
		return []Finding{newFinding("LBL005", fmt.Sprintf("%s '%s' differs from the encoded %s '%s'", key, *printed, what, *enc))}
	}
	return nil
}
