package main

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

const (
	hri1    = "(01)02000000000015(17)281130(10)DEMO-LOT-1001(21)DEMO-SN-0001"
	aidc1   = "]d201020000000000151728113010DEMO-LOT-1001<GS>21DEMO-SN-0001"
	printed = "printed_expiry = 2028-11-30\nprinted_lot = DEMO-LOT-1001\nprinted_serial = DEMO-SN-0001\n"
)

func ruleIDs(fs []Finding) []string {
	out := []string{}
	for _, f := range fs {
		out = append(out, f.Rule)
	}
	return out
}

// recordRules gives the rule IDs for one record made of the given lines.
func recordRules(t *testing.T, lines string, allowRestricted bool) []string {
	t.Helper()
	recs, err := parseFile("[label T]\n" + lines)
	if err != nil {
		t.Fatal(err)
	}
	return ruleIDs(checkRecord(recs[0], Opts{RefYear: 2026, AllowRestricted: allowRestricted}).Findings)
}

func gs1Rec(hri, aidc string) string {
	return fmt.Sprintf("udi_hri = %s\nudi_aidc = %s\n%s", hri, aidc, printed)
}

func hibRec(data, printedLines string) string {
	c, _ := mod43(data)
	s := data + string(c)
	return fmt.Sprintf("udi_hri = %s\nudi_aidc = %s\n%s", s, s, printedLines)
}

func icbRec(s string) string { return fmt.Sprintf("udi_hri = %s\nudi_aidc = %s\n", s, s) }

func withCheck(data string) string {
	c, _ := mod43(data)
	return data + string(c)
}

// One case per rule ID: the record gives exactly that rule (from the original rule tests).
func TestEachRuleFires(t *testing.T) {
	noDI := "udi_hri = (17)281130(10)DEMO-LOT-1001\nudi_aidc = ]d21728113010DEMO-LOT-1001\nprinted_expiry = 2028-11-30\nprinted_lot = DEMO-LOT-1001\n"
	badLot := "udi_hri = (01)02000000000015(10)DEMO#1\nudi_aidc = ]d2010200000000001510DEMO#1\nprinted_lot = DEMO#1\n"
	hibX := "udi_hri = +A999DEMO10010/$$3281130DEMOLOT1001/SDEMOSN0001X\nudi_aidc = +A999DEMO10010/$$3281130DEMOLOT1001/SDEMOSN0001X\nprinted_expiry = 2028-11-30\nprinted_lot = DEMOLOT1001\nprinted_serial = DEMOSN0001\n"
	r := strings.ReplaceAll
	cases := []struct {
		rule       string
		lines      string
		restricted bool
	}{
		{"UDI001", "udi_hri = 0102000000000015\nudi_aidc = 0102000000000015\n", false},
		{"UDI002", gs1Rec(hri1, "]d299123"), false},
		{"UDI003", noDI, false},
		{"UDI004", gs1Rec(r(hri1, "0015", "0016"), r(aidc1, "0015", "0016")), false},
		{"UDI005", gs1Rec(r(hri1, "281130", "281131"), r(aidc1, "281130", "281131")), false},
		{"UDI006", badLot, false},
		{"UDI007", gs1Rec(hri1+"(240)ABC", aidc1+"<GS>240ABC"), false},
		{"UDI008", gs1Rec(hri1, r(aidc1, "LOT-1001", "LOT-1002")), false},
		{"UDI009", gs1Rec(hri1, aidc1+"<GS>"), false},
		{"UDI010", gs1Rec(hri1, r(aidc1, "]d2", "")), false},
		{"UDI011", gs1Rec("(17)281130(01)02000000000015(10)DEMO-LOT-1001(21)DEMO-SN-0001", aidc1), false},
		{"UDI012", gs1Rec(hri1+"(21)DEMO-SN-0002", aidc1+"<GS>21DEMO-SN-0002"), false},
		{"UDI013", gs1Rec(hri1, aidc1), true},
		{"HIB001", hibX, false},
		{"HIB002", hibRec("+9999DEMO10010", ""), false},
		{"HIB003", hibRec("+A999DEMO10010/$LOT1", "printed_lot = LOT1\n"), false},
		{"ICB001", icbRec("=/A9999DEMO10T001"), false},
		{"ICB002", icbRec("=/A9999DEMO10T0001=)12345"), false},
		{"LBL001", fmt.Sprintf("udi_hri = %s\nudi_aidc = %s\n%s", hri1, aidc1, r(printed, "2028-11-30", "30.11.2028")), false},
		{"LBL002", hibRec("+A999DEMO10010/$$3281130LOT1", "printed_expiry = 2028-12-31\nprinted_lot = LOT1\n"), false},
		{"LBL003", gs1Rec("(01)02000000000015(17)281130(10)DEMO-LOT-1001", "]d201020000000000151728113010DEMO-LOT-1001"), false},
		{"LBL004", hibRec("+A999DEMO10010/$$7LOT1", ""), false},
		{"LBL005", fmt.Sprintf("udi_hri = %s\nudi_aidc = %s\n%s", hri1, aidc1, r(printed, "DEMO-LOT-1001", "DEMO-LOT-9999")), false},
		{"LBL006", "udi_hri = =/A9999DEMO10T0001\n", false},
	}
	for _, c := range cases {
		t.Run(c.rule, func(t *testing.T) {
			// UDI013 is the one case that runs without --allow-restricted.
			got := recordRules(t, c.lines, !c.restricted)
			if !slices.Equal(got, []string{c.rule}) {
				t.Errorf("got %v, want [%s]", got, c.rule)
			}
		})
	}
}

// Clean records give no finding: no rule fires.
func TestCleanRecordsGiveNoFinding(t *testing.T) {
	cases := map[string]string{
		"gs1":          gs1Rec(hri1, aidc1),
		"hibcc":        hibRec("+A999DEMO10010/$$3281130DEMOLOT1001/SDEMOSN0001", "printed_expiry = 2028-11-30\nprinted_lot = DEMOLOT1001\nprinted_serial = DEMOSN0001\n"),
		"iccbba":       "udi_hri = =/A9999DEMO10T0001 =,000001 =>028334 &,1000000DEMOLOT00001\nudi_aidc = =/A9999DEMO10T0001=,000001=>028334&,1000000DEMOLOT00001\nprinted_expiry = 2028-11-29\nprinted_lot = 000000DEMOLOT00001\nprinted_serial = 000001\n",
		"month only":   gs1Rec(strings.ReplaceAll(hri1, "281130", "281100"), strings.ReplaceAll(aidc1, "281130", "281100")),
		"gs1 parse ok": gs1Rec(hri1, "<FNC1>"+strings.TrimPrefix(aidc1, "]d2")),
	}
	for name, lines := range cases {
		t.Run(name, func(t *testing.T) {
			if got := recordRules(t, lines, true); len(got) != 0 {
				t.Errorf("got %v", got)
			}
		})
	}
}

func TestSeverity(t *testing.T) {
	for _, r := range []string{"UDI007", "UDI009", "UDI011", "UDI013", "HIB003", "LBL004"} {
		if newFinding(r, "").Severity() != "warning" {
			t.Errorf("%s should be a warning", r)
		}
	}
	for _, r := range []string{"UDI001", "UDI004", "UDI008", "HIB001", "ICB001", "LBL001", "LBL006"} {
		if !newFinding(r, "").IsError() {
			t.Errorf("%s should be an error", r)
		}
	}
}

func TestParseFileErrors(t *testing.T) {
	cases := []struct{ text, want string }{
		{"[label A]\ncolour = red\n", "line 2: unknown key 'colour'"},
		{"udi_hri = (01)1\n", "line 1: key before the first [label ID] header"},
		{"[label A]\nagency = xyz\n", "line 2: agency must be gs1, hibcc, or iccbba"},
		{"[label ]\n", "line 1: bad label header '[label ]'"},
		{"[label A]\nno equals sign\n", "line 2: expected 'key = value' or '[label ID]'"},
		{"[label A]\nprinted_lot = 1\nprinted_lot = 2\n", "line 3: duplicate key 'printed_lot'"},
	}
	for _, c := range cases {
		_, err := parseFile(c.text)
		if err == nil || err.Error() != c.want {
			t.Errorf("%q: got %v, want %s", c.text, err, c.want)
		}
	}
	recs, err := parseFile(string(rune(0xFEFF)) + "# c\r\n\r\n[label A]\r\nudi_hri = =/X\r\n")
	if err != nil || *recs[0].UDIHRI != "=/X" {
		t.Errorf("comment, BOM, and CRLF: %v", err)
	}
}

func TestCenturyRule(t *testing.T) {
	cases := []struct{ yy, ref, want int }{
		{28, 2026, 2028}, {76, 2026, 2076}, {77, 2026, 1977},
		{25, 2075, 2125}, {26, 2075, 2026}, {0, 2075, 2100}, {99, 2000, 1999},
	}
	for _, c := range cases {
		if got := gs1Year(c.yy, c.ref); got != c.want {
			t.Errorf("gs1Year(%d, %d) = %d, want %d", c.yy, c.ref, got, c.want)
		}
	}
}

func TestMakeDate(t *testing.T) {
	cases := []struct {
		y, m, d int
		day0    bool
		want    string // "" = not a real date
	}{
		{2028, 2, 29, false, "2028-02-29"}, {2000, 2, 29, false, "2000-02-29"},
		{2027, 2, 29, false, ""}, {2100, 2, 29, false, ""},
		{2028, 13, 1, false, ""}, {2028, 4, 31, false, ""}, {2028, 0, 1, true, ""},
		{2028, 11, 0, true, "2028-11"}, {2028, 11, 0, false, ""},
	}
	for _, c := range cases {
		got := ""
		if d := makeDate(c.y, c.m, c.d, c.day0); d != nil {
			got = d.ISO()
		}
		if got != c.want {
			t.Errorf("makeDate(%d,%d,%d,%v) = %q, want %q", c.y, c.m, c.d, c.day0, got, c.want)
		}
	}
	if !sameDate(*parseISO("2028-11-30"), *makeDate(2028, 11, 0, true)) {
		t.Error("a month-only date must compare year and month only")
	}
}

func TestCheckDigit(t *testing.T) {
	cases := []struct {
		body string
		want int
		ok   bool
	}{
		{"0200000000001", 5, true}, {"0950110153000", 3, true}, {"0000000000000", 0, true}, {"12345678901X3", 0, false},
	}
	for _, c := range cases {
		if got, ok := checkDigit(c.body); got != c.want || ok != c.ok {
			t.Errorf("checkDigit(%s) = %d, %v", c.body, got, ok)
		}
	}
	fs := checkGTIN("02000000000023", true)
	if len(fs) != 1 || !strings.Contains(fs[0].Message, "expected 2") {
		t.Errorf("got %v", fs)
	}
}

func TestParseHRI(t *testing.T) {
	els, f := parseHRI(hri1)
	if f != nil || len(els) != 4 || els[2].Value != "DEMO-LOT-1001" || els[1].Pos != 18 {
		t.Fatalf("got %v %v", els, f)
	}
	if els, _ := parseHRI("(01)02000000000015(10)A(B)C"); els[1].Value != "A(B)C" {
		t.Errorf("parenthesis inside a value: %v", els)
	}
	bad := []struct{ in, msg string }{
		{"(01)02000000000015(99)X", "unknown AI (99)"},
		{"(01)02000000000015(10)", "empty value for AI (10)"},
		{"01020000000000151728113", "GS1 plain text must start with '(' and an AI"},
		{"(01", "no ')' after position 0"},
	}
	for _, c := range bad {
		if _, f := parseHRI(c.in); f == nil || f.Rule != "UDI001" || f.Message != c.msg {
			t.Errorf("%s: got %v", c.in, f)
		}
	}
}

func TestParseAIDCRules(t *testing.T) {
	cases := []struct {
		in   string
		want []string
	}{
		{aidc1, nil},
		{"<FNC1>0102000000000015", nil},
		{"]d210LOT1\x1d21SN1", nil},
		{"]d210LOT1<GS>", []string{"UDI009"}},
		{"]d20102000000000015<GS>10LOT1", []string{"UDI009"}},
		{"]d210LOT1<FNC1>21SN1", []string{"UDI010"}},
		{"0102000000000015", []string{"UDI010"}},
		{"]d2990001", []string{"UDI002"}},
		{"]d201020000000", []string{"UDI002"}},
		{"]C10102000000000015", []string{"UDI009"}},
		{"]d2240" + strings.Repeat("A", 31), []string{"UDI002"}},
	}
	for _, c := range cases {
		got := ruleIDs(parseAIDC(c.in).Parse)
		if !slices.Equal(got, append([]string{}, c.want...)) {
			t.Errorf("%q: got %v, want %v", c.in, got, c.want)
		}
	}
	if a := parseAIDC("]d210LOT1\x1d21SN1"); len(a.Elements) != 2 || a.Elements[1].Value != "SN1" {
		t.Errorf("GS byte: %v", a.Elements)
	}
	if parseAIDC("]d2990001").OK {
		t.Error("an unknown AI must stop the parse")
	}
}

func TestBuildRoundTrip(t *testing.T) {
	els, _ := parseHRI(hri1)
	if got := buildAIDC(els); got != aidc1 {
		t.Errorf("buildAIDC = %s", got)
	}
	if got := buildHRI(parseAIDC(aidc1).Elements); got != hri1 {
		t.Errorf("buildHRI = %s", got)
	}
	if got := buildHRI(parseAIDC("]d2172811300102000000000015").Elements); got != "(01)02000000000015(17)281130" {
		t.Errorf("DI first: %s", got)
	}
	els, _ = parseHRI("(10)LOT1(01)02000000000015(21)SN1")
	if got := buildAIDC(els); got != "]d210LOT1<GS>010200000000001521SN1" {
		t.Errorf("buildAIDC order: %s", got)
	}
}

func TestMod43(t *testing.T) {
	for in, want := range map[string]byte{
		"+A123BJC5D6E71": 'G',
		"+A999DEMO10010/$$3281130DEMOLOT1001/SDEMOSN0001": 'T',
	} {
		if got, ok := mod43(in); !ok || got != want {
			t.Errorf("mod43(%s) = %c", in, got)
		}
	}
	if _, ok := mod43("+a"); ok {
		t.Error("lower case is outside the modulo 43 set")
	}
}

func TestHIBCCPrimaryOnly(t *testing.T) {
	a := analyzeHIBCC("+A123BJC5D6E71G")
	if !a.OK || len(a.Content) != 0 || len(a.Elements) != 1 {
		t.Fatalf("got %+v", a)
	}
	if _, text := describeHIBCC(a.Elements[0]); text != "LIC A123 PCN BJC5D6E7 unit of measure 1" {
		t.Errorf("describe: %s", text)
	}
}

func TestHIBCCDateForms(t *testing.T) {
	cases := []struct{ sec, iso string }{
		{"$$1128LOT1", "2028-11"},
		{"$$2113028LOT1", "2028-11-30"},
		{"$$3281130LOT1", "2028-11-30"},
		{"$$428113023LOT1", "2028-11-30"},
		{"$$528335LOT1", "2028-11-30"},
		{"$$62833523LOT1", "2028-11-30"},
	}
	for _, c := range cases {
		a := analyzeHIBCC(withCheck("+A999DEMO10010/" + c.sec))
		if len(a.Content) != 0 || a.Fields.Expiry.Date == nil || a.Fields.Expiry.Date.ISO() != c.iso || *a.Fields.Lot != "LOT1" {
			t.Errorf("%s: content %v, fields %+v", c.sec, a.Content, a.Fields)
		}
	}
	for _, sec := range []string{"$$1328LOT1", "$$3280230LOT1", "$$428113024LOT1", "$$527366LOT1"} {
		if got := ruleIDs(analyzeHIBCC(withCheck("+A999DEMO10010/" + sec)).Content); !slices.Equal(got, []string{"UDI005"}) {
			t.Errorf("%s: got %v", sec, got)
		}
	}
}

func TestHIBCCSecondaryForms(t *testing.T) {
	a := analyzeHIBCC(withCheck("+A999DEMO10010/$$7LOT77"))
	if len(a.Content) != 0 || *a.Fields.Lot != "LOT77" || a.Fields.Expiry.Present {
		t.Errorf("$$7: %+v", a)
	}
	a = analyzeHIBCC(withCheck("+A999DEMO10010/$$+3281130SN42"))
	if len(a.Content) != 0 || *a.Fields.Serial != "SN42" || a.Fields.Lot != nil || a.Elements[1].AI != "$$+3" {
		t.Errorf("$$+3: %+v", a)
	}
	a = analyzeHIBCC(withCheck("+A999DEMO10010/$$7LOT1/SSN9"))
	if len(a.Content) != 0 || *a.Fields.Serial != "SN9" || a.Elements[2].AI != "/S" {
		t.Errorf("/S: %+v", a)
	}
	a = analyzeHIBCC(withCheck("+A999DEMO10010/$$7LOT1/16D20260115"))
	if len(a.Content) != 0 || a.Fields.Mfg.Date.ISO() != "2026-01-15" {
		t.Errorf("/16D: %+v", a)
	}
	a = analyzeHIBCC(withCheck("+A999DEMO10010/$$7LOT1/14D20281130"))
	name, text := describeHIBCC(a.Elements[2])
	if len(a.Content) != 0 || a.Fields.Expiry.Date.ISO() != "2028-11-30" || name != "EXPIRY" || text != "2028-11-30" {
		t.Errorf("/14D: %+v", a)
	}
}

func TestICCBBAEachIdentifier(t *testing.T) {
	const s016 = "=/A9999DEMO10T0001=,000001=>028334&,1000000DEMOLOT00001"
	a := analyzeICCBBA(s016+"=}026015=A99992612345600", true)
	var ais []string
	for _, e := range a.Elements {
		ais = append(ais, e.AI)
	}
	if len(a.Content) != 0 || !slices.Equal(ais, []string{"=/", "=,", "=>", "&,1", "=}", "="}) {
		t.Fatalf("content %v, ais %v", a.Content, ais)
	}
	f := a.Fields
	if f.Expiry.Date.ISO() != "2028-11-29" || f.Mfg.Date.ISO() != "2026-01-15" || *f.Lot != "000000DEMOLOT00001" || *f.Serial != "000001" {
		t.Errorf("fields %+v", f)
	}
	if name, text := describeICCBBA(a.Elements[5]); name != "DIN" || text != "A99992612345600" {
		t.Errorf("DIN: %s %s", name, text)
	}
}

func TestICCBBARules(t *testing.T) {
	cases := []struct {
		in      string
		payload bool
		want    []string
	}{
		{"=,000001=/A9999DEMO10T0001", true, []string{"UDI011"}},
		{"=/A9999DEMO10T0001 =,000001 =>028334", false, []string{}},
		{"=/A9999DEMO10T0001 =,000001", true, []string{"ICB001"}},
		{"=/A9999DEMO10T0001&9XYZ", true, []string{"ICB002"}},
		{"=/A9999DEMO10T0001=)1234", true, []string{"ICB002"}},
		{"=/A9999DEMO10T0001&,100000DEMOLOT00017", true, []string{"ICB001"}},
		{"=/A9999DEMO10T0001=>028367", true, []string{"UDI005"}},
		{"=,000001", true, []string{"UDI003"}},
		{"=/A9999DEMO10T0001=,000001=,000002", true, []string{"UDI012"}},
	}
	for _, c := range cases {
		if got := ruleIDs(analyzeICCBBA(c.in, c.payload).Content); !slices.Equal(got, c.want) {
			t.Errorf("%q: got %v, want %v", c.in, got, c.want)
		}
	}
}

func TestJulian(t *testing.T) {
	if d := julian("028366"); d == nil || d.ISO() != "2028-12-31" {
		t.Errorf("day 366 of a leap year: %v", d)
	}
	if julian("027366") != nil || julian("028367") != nil || julian("028000") != nil {
		t.Error("day out of range must give no date")
	}
}

func TestJSONStr(t *testing.T) {
	if got := jsonStr("a\"b\\c\nd\x1de"); got != `"a\"b\\c\nd\u001de"` {
		t.Errorf("got %s", got)
	}
}

func TestDetectAgency(t *testing.T) {
	cases := map[string]Agency{
		"(01)1": GS1, "]d201": GS1, "<FNC1>01": GS1, "  +A999": HIBCC, "=/A": ICCBBA, "&,1": ICCBBA, "0101": "", "]C1": "",
	}
	for in, want := range cases {
		if got, _ := detectAgency(in); got != want {
			t.Errorf("%q: got %q, want %q", in, got, want)
		}
	}
}
