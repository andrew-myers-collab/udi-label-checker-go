package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// runCLI runs the command like main does and gives stdout, stderr, and the exit code.
func runCLI(args ...string) (string, string, int) {
	var stderr strings.Builder
	out, code, err := run(args, &stderr)
	if err != nil {
		fmt.Fprintf(&stderr, "udicheck: %v\n%s\n", err, usage)
		return "", stderr.String(), 2
	}
	return out, stderr.String(), code
}

func lf(s string) string { return strings.ReplaceAll(s, "\r\n", "\n") }

type goldenCase struct {
	Name   string   `json:"name"`
	Args   []string `json:"args"`
	Exit   int      `json:"exit"`
	Stdout string   `json:"stdout"`
}

func loadGolden(t *testing.T) []goldenCase {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("golden", "cases.json"))
	if err != nil {
		t.Fatal(err)
	}
	var cases []goldenCase
	if err := json.Unmarshal(data, &cases); err != nil {
		t.Fatal(err)
	}
	return cases
}

func TestGoldenCaseCount(t *testing.T) {
	if n := len(loadGolden(t)); n < 3 {
		t.Fatalf("want 3 or more golden cases, got %d", n)
	}
}

// Each golden case: the port output equals the output of the original.
func TestGolden(t *testing.T) {
	for _, c := range loadGolden(t) {
		t.Run(c.Name, func(t *testing.T) {
			want, err := os.ReadFile(filepath.Join("golden", c.Stdout))
			if err != nil {
				t.Fatal(err)
			}
			got, stderr, code := runCLI(c.Args...)
			if code != c.Exit {
				t.Errorf("exit %d, want %d; stderr: %s", code, c.Exit, stderr)
			}
			if lf(got) != lf(string(want)) {
				t.Errorf("stdout differs\n--- got ---\n%s\n--- want ---\n%s", got, want)
			}
		})
	}
}

// The sample in samples/ is the same file as the golden input.
func TestSampleFilesMatch(t *testing.T) {
	a, err1 := os.ReadFile(filepath.Join("samples", "labels.lbl"))
	b, err2 := os.ReadFile(filepath.Join("golden", "labels.lbl"))
	if err1 != nil || err2 != nil {
		t.Fatal(err1, err2)
	}
	if lf(string(a)) != lf(string(b)) || lf(string(a)) != lf(sampleLabels) {
		t.Fatal("samples/labels.lbl, golden/labels.lbl, and the embedded sample differ")
	}
}

// Expected rule IDs per sample record, from the original tests/cli.rs.
func TestSamplesGiveExpectedRules(t *testing.T) {
	want := map[string][]string{
		"DEMO-LBL-002": {"UDI004"}, "DEMO-LBL-003": {"UDI005"}, "DEMO-LBL-004": {"UDI006"},
		"DEMO-LBL-005": {"UDI006"}, "DEMO-LBL-006": {"LBL001"}, "DEMO-LBL-007": {"UDI008"},
		"DEMO-LBL-008": {"LBL003"}, "DEMO-LBL-009": {"UDI010"}, "DEMO-LBL-010": {"UDI011"},
		"DEMO-LBL-012": {"UDI012"}, "DEMO-LBL-014": {"HIB001"}, "DEMO-LBL-015": {"LBL002"},
		"DEMO-LBL-017": {"ICB001"}, "DEMO-LBL-018": {"UDI005"},
	}
	out, _, code := runCLI("check", "--ref-year", "2026", "--allow-restricted", "samples/labels.lbl")
	got := map[string][]string{}
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		if id, rest, ok := strings.Cut(line, ": "); ok {
			got[id] = append(got[id], strings.Fields(rest)[0])
		}
	}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("rules per label:\n got %v\nwant %v", got, want)
	}
	if !strings.HasSuffix(out, "18 label(s), 13 error(s), 1 warning(s)\n") || code != 1 {
		t.Errorf("exit %d, output:\n%s", code, out)
	}
}

func TestExitCodes(t *testing.T) {
	const hri001 = "(01)02000000000015(17)281130(10)DEMO-LOT-1001(21)DEMO-SN-0001"
	cases := []struct {
		name     string
		args     []string
		exit     int
		contains string
	}{
		{"hibcc clean", []string{"parse", "--aidc", "--ref-year", "2026", "+A999DEMO10010/$$3281130DEMOLOT1001/SDEMOSN0001T"}, 0, "agency: hibcc"},
		{"restricted GTIN is a warning only", []string{"parse", "--ref-year", "2026", hri001}, 0, "UDI013 warning"},
		{"wrong check digit", []string{"parse", "(01)02000000000016"}, 1, "UDI004 error"},
		{"unknown agency", []string{"parse", "0102000000000015"}, 1, "UDI001 error: unknown issuing agency format"},
		{"aidc of bad plain text", []string{"aidc", "(99)X"}, 1, "UDI001 error: unknown AI (99)"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			out, _, code := runCLI(c.args...)
			if code != c.exit || !strings.Contains(out, c.contains) {
				t.Errorf("exit %d (want %d), output:\n%s", code, c.exit, out)
			}
		})
	}
}

func TestUsageErrorsExit2(t *testing.T) {
	dir := t.TempDir()
	badKey := filepath.Join(dir, "bad-key.lbl")
	if err := os.WriteFile(badKey, []byte("[label X]\ncolour = red\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name   string
		args   []string
		stderr string
	}{
		{"no command", nil, "no command"},
		{"check without file", []string{"check"}, "exactly one FILE"},
		{"missing file", []string{"check", filepath.Join(dir, "no-such-file.lbl")}, "cannot read"},
		{"unknown key", []string{"check", badKey}, "unknown key 'colour'"},
		{"wrong option", []string{"parse", "--format", "x", "y"}, "unknown option --format"},
		{"bad format value", []string{"check", "--format", "xml", "samples/labels.lbl"}, "bad --format 'xml'"},
		{"bad ref year", []string{"check", "--ref-year", "abc", "samples/labels.lbl"}, "bad --ref-year 'abc'"},
		{"ref year out of range", []string{"parse", "--ref-year", "99", "(01)02000000000015"}, "bad --ref-year '99'"},
		{"bad agency", []string{"parse", "--agency", "xyz", "+A"}, "bad --agency 'xyz'"},
		{"option without value", []string{"parse", "x", "--agency"}, "--agency needs a value"},
		{"unknown command", []string{"frobnicate"}, "unknown command or arguments: frobnicate"},
		{"demo with arguments", []string{"demo", "x"}, "unknown command"},
		{"aidc is GS1 only", []string{"aidc", "+A999DEMO10010/$$3281130DEMOLOT1001/SDEMOSN0001T"}, "GS1 only"},
		{"hri is GS1 only", []string{"hri", "=/A9999DEMO10T0001"}, "GS1 only"},
		{"hri unknown agency", []string{"hri", "XYZ"}, "unknown issuing agency format (GS1 only)"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			out, stderr, code := runCLI(c.args...)
			if code != 2 || out != "" || !strings.Contains(stderr, c.stderr) {
				t.Errorf("exit %d, stdout %q, stderr %q", code, out, stderr)
			}
		})
	}
}

func TestEmptyFileGivesNoLabels(t *testing.T) {
	p := filepath.Join(t.TempDir(), "empty.lbl")
	if err := os.WriteFile(p, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	out, _, code := runCLI("check", p)
	if code != 0 || out != "0 label(s), 0 error(s), 0 warning(s)\n" {
		t.Errorf("exit %d, output %q", code, out)
	}
}

// JSON fragments that the original tests/cli.rs asserts.
func TestJSONShape(t *testing.T) {
	j, _, code := runCLI("check", "--format", "json", "--ref-year", "2026", "--allow-restricted", "samples/labels.lbl")
	if code != 1 {
		t.Errorf("exit %d", code)
	}
	if !strings.HasPrefix(j, `{"labels":[{"id":"DEMO-LBL-001","agency":"gs1","valid":true,"elements":[{"ai":"01","name":"GTIN","value":"02000000000015","text":"(01)02000000000015"}`) {
		t.Errorf("bad start: %.200s", j)
	}
	for _, frag := range []string{
		`{"id":"DEMO-LBL-002","agency":"gs1","valid":false,`,
		`"findings":[{"rule":"UDI004","severity":"error","message":`,
		`{"ai":"$$3","name":"EXPIRY + LOT","value":"281130DEMOLOT1001"`,
		`{"ai":"=>","name":"EXPIRY","value":"028334","text":"2028-11-29"}`,
	} {
		if !strings.Contains(j, frag) {
			t.Errorf("missing %s", frag)
		}
	}
	if !strings.HasSuffix(strings.TrimSpace(j), `"summary":{"labels":18,"errors":13,"warnings":1}}`) {
		t.Errorf("bad end: %s", j[max(0, len(j)-120):])
	}
	var v map[string]any
	if err := json.Unmarshal([]byte(j), &v); err != nil {
		t.Errorf("not valid JSON: %v", err)
	}
}

func TestParseJSON(t *testing.T) {
	out, _, code := runCLI("parse", "--json", "0102000000000015")
	want := `{"agency":null,"valid":false,"elements":[],"findings":[{"rule":"UDI001","severity":"error","message":"unknown issuing agency format"}]}` + "\n"
	if code != 1 || out != want {
		t.Errorf("exit %d, got %s", code, out)
	}
}

func TestRoundTripRecord001(t *testing.T) {
	const hri = "(01)02000000000015(17)281130(10)DEMO-LOT-1001(21)DEMO-SN-0001"
	payload, _, code := runCLI("aidc", hri)
	if code != 0 {
		t.Fatalf("aidc exit %d", code)
	}
	back, _, code := runCLI("hri", strings.TrimSpace(payload))
	if code != 0 || strings.TrimSpace(back) != hri {
		t.Errorf("exit %d, got %q", code, back)
	}
}

func TestHRIWritesFindingsToStderr(t *testing.T) {
	out, stderr, code := runCLI("hri", "]d210LOT1<GS>")
	if code != 0 || out != "(10)LOT1\n" || !strings.Contains(stderr, "UDI009 warning: trailing GS after AI (10)") {
		t.Errorf("exit %d, stdout %q, stderr %q", code, out, stderr)
	}
	out, _, code = runCLI("hri", "]d2990001")
	if code != 1 || out != "" {
		t.Errorf("unknown AI: exit %d, stdout %q", code, out)
	}
}

func TestDemoRunsAndExits0(t *testing.T) {
	out, _, code := runCLI("demo")
	for _, s := range []string{"DEMO-LBL-002: UDI004 error: ", "18 label(s), 13 error(s), 1 warning(s)", "agency: iccbba"} {
		if !strings.Contains(out, s) {
			t.Errorf("demo output has no %q", s)
		}
	}
	if code != 0 {
		t.Errorf("exit %d", code)
	}
}
