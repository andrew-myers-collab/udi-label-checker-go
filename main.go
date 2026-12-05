// Command udicheck parses UDI strings (GS1, HIBCC, ICCBBA) and cross-checks them against printed label fields.
package main

import (
	_ "embed"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const usage = `usage:
  udicheck check FILE [--ref-year YYYY] [--format text|json] [--allow-restricted]
  udicheck parse [--aidc] [--agency gs1|hibcc|iccbba] [--ref-year YYYY] [--json] STRING
  udicheck aidc HRI
  udicheck hri PAYLOAD
  udicheck demo`

//go:embed samples/labels.lbl
var sampleLabels string

func main() {
	out, code, err := run(os.Args[1:], os.Stderr)
	if err != nil {
		fmt.Fprintf(os.Stderr, "udicheck: %v\n%s\n", err, usage)
		os.Exit(2)
	}
	fmt.Print(out)
	os.Exit(code)
}

// run gives the stdout text and exit code, or an error for a usage error or unreadable file (exit 2).
func run(args []string, stderr io.Writer) (string, int, error) {
	if len(args) == 0 {
		return "", 2, errors.New("no command")
	}
	cmd, rest := args[0], args[1:]
	switch {
	case cmd == "check":
		return cmdCheck(rest)
	case cmd == "parse":
		return cmdParse(rest)
	case cmd == "aidc":
		return cmdAIDC(rest)
	case cmd == "hri":
		return cmdHRI(rest, stderr)
	case cmd == "demo" && len(rest) == 0:
		return demo(stderr), 0, nil
	}
	return "", 2, fmt.Errorf("unknown command or arguments: %s", strings.Join(args, " "))
}

// options holds parsed options; the last use of an option wins.
type options map[string]string

// splitArgs splits arguments into options and positionals. Valued options take the next argument.
func splitArgs(args, valued, bare []string) (options, []string, error) {
	opts := options{}
	var pos []string
	for i := 0; i < len(args); i++ {
		x := args[i]
		switch {
		case contains(valued, x):
			if i+1 >= len(args) {
				return nil, nil, fmt.Errorf("%s needs a value", x)
			}
			i++
			opts[x] = args[i]
		case contains(bare, x):
			opts[x] = ""
		case strings.HasPrefix(x, "--"):
			return nil, nil, fmt.Errorf("unknown option %s", x)
		default:
			pos = append(pos, x)
		}
	}
	return opts, pos, nil
}

func contains(list []string, x string) bool {
	for _, s := range list {
		if s == x {
			return true
		}
	}
	return false
}

func (o options) has(k string) bool { _, ok := o[k]; return ok }

func refYear(o options) (int, error) {
	s, ok := o["--ref-year"]
	if !ok {
		return time.Now().UTC().Year(), nil
	}
	y, err := strconv.Atoi(s)
	if err != nil || y < 1000 || y > 9999 {
		return 0, fmt.Errorf("bad --ref-year '%s'", s)
	}
	return y, nil
}

func cmdCheck(rest []string) (string, int, error) {
	opts, pos, err := splitArgs(rest, []string{"--ref-year", "--format"}, []string{"--allow-restricted"})
	if err != nil {
		return "", 2, err
	}
	if len(pos) != 1 {
		return "", 2, errors.New("check needs exactly one FILE")
	}
	file := pos[0]
	y, err := refYear(opts)
	if err != nil {
		return "", 2, err
	}
	o := Opts{RefYear: y, AllowRestricted: opts.has("--allow-restricted")}
	asJSON := false
	if f, ok := opts["--format"]; ok {
		switch f {
		case "text":
		case "json":
			asJSON = true
		default:
			return "", 2, fmt.Errorf("bad --format '%s'", f)
		}
	}
	data, err := os.ReadFile(file)
	if err != nil {
		return "", 2, fmt.Errorf("cannot read %s: %v", file, err)
	}
	if !utf8.Valid(data) {
		return "", 2, fmt.Errorf("cannot read %s: not valid UTF-8", file)
	}
	recs, err := parseFile(string(data))
	if err != nil {
		return "", 2, fmt.Errorf("%s: %v", file, err)
	}
	out, code := report(recs, o, asJSON)
	return out, code, nil
}

func report(recs []*Record, o Opts, asJSON bool) (string, int) {
	var b strings.Builder
	errs, warns := 0, 0
	labels := make([]string, 0, len(recs))
	var text strings.Builder
	for _, r := range recs {
		x := checkRecord(r, o)
		for _, f := range x.Findings {
			if f.IsError() {
				errs++
			} else {
				warns++
			}
			fmt.Fprintf(&text, "%s: %s %s: %s\n", x.ID, f.Rule, f.Severity(), f.Message)
		}
		labels = append(labels, labelJSON(x.ID, true, x.Agency, x.Elements, x.Findings))
	}
	if asJSON {
		fmt.Fprintf(&b, `{"labels":[%s],"summary":{"labels":%d,"errors":%d,"warnings":%d}}`+"\n",
			strings.Join(labels, ","), len(recs), errs, warns)
	} else {
		b.WriteString(text.String())
		fmt.Fprintf(&b, "%d label(s), %d error(s), %d warning(s)\n", len(recs), errs, warns)
	}
	return b.String(), exitCode(errs > 0)
}

func exitCode(errs bool) int {
	if errs {
		return 1
	}
	return 0
}

// labelJSON writes one label (or one parse result when withID is false) as a JSON object.
func labelJSON(id string, withID bool, ag Agency, els []Element, fs []Finding) string {
	elsJ := make([]string, 0, len(els))
	for _, e := range els {
		name, text := "", ""
		if ag != "" {
			name, text = describe(ag, e)
		}
		elsJ = append(elsJ, fmt.Sprintf(`{"ai":%s,"name":%s,"value":%s,"text":%s}`,
			jsonStr(e.AI), jsonStr(name), jsonStr(e.Value), jsonStr(text)))
	}
	fsJ := make([]string, 0, len(fs))
	for _, f := range fs {
		fsJ = append(fsJ, fmt.Sprintf(`{"rule":%s,"severity":%s,"message":%s}`,
			jsonStr(f.Rule), jsonStr(f.Severity()), jsonStr(f.Message)))
	}
	idJ := ""
	if withID {
		idJ = `"id":` + jsonStr(id) + ","
	}
	agJ := "null"
	if ag != "" {
		agJ = jsonStr(string(ag))
	}
	return fmt.Sprintf(`{%s"agency":%s,"valid":%t,"elements":[%s],"findings":[%s]}`,
		idJ, agJ, !anyError(fs), strings.Join(elsJ, ","), strings.Join(fsJ, ","))
}

func cmdParse(rest []string) (string, int, error) {
	opts, pos, err := splitArgs(rest, []string{"--agency", "--ref-year"}, []string{"--aidc", "--json"})
	if err != nil {
		return "", 2, err
	}
	if len(pos) != 1 {
		return "", 2, errors.New("parse needs exactly one STRING")
	}
	input := pos[0]
	var ag Agency
	if n, ok := opts["--agency"]; ok {
		if ag, ok = agencyFromName(n); !ok {
			return "", 2, fmt.Errorf("bad --agency '%s'", n)
		}
	} else {
		ag, _ = detectAgency(input)
	}
	y, err := refYear(opts)
	if err != nil {
		return "", 2, err
	}
	out, code := parseReport(input, ag, opts.has("--aidc"), opts.has("--json"), Opts{RefYear: y})
	return out, code, nil
}

// parseReport reads one string; an empty agency means "unknown".
func parseReport(input string, ag Agency, payload, asJSON bool, o Opts) (string, int) {
	var els []Element
	var fs []Finding
	if ag == "" {
		fs = []Finding{newFinding("UDI001", "unknown issuing agency format")}
	} else {
		a := analyze(ag, input, payload, o)
		els, fs = a.Elements, append(a.Parse, a.Content...)
	}
	code := exitCode(anyError(fs))
	if asJSON {
		return labelJSON("", false, ag, els, fs) + "\n", code
	}
	var b strings.Builder
	if ag != "" {
		fmt.Fprintf(&b, "agency: %s\n", ag)
		for _, e := range els {
			name, text := describe(ag, e)
			fmt.Fprintf(&b, "  [%d] %s %s: %s\n", e.Pos, e.AI, name, text)
		}
	}
	for _, f := range fs {
		fmt.Fprintf(&b, "%s %s: %s\n", f.Rule, f.Severity(), f.Message)
	}
	return b.String(), code
}

func gs1Only(s string) error {
	switch ag, ok := detectAgency(s); {
	case !ok:
		return errors.New("unknown issuing agency format (GS1 only)")
	case ag != GS1:
		return errors.New("GS1 only")
	}
	return nil
}

func cmdAIDC(rest []string) (string, int, error) {
	if len(rest) != 1 {
		return "", 2, errors.New("aidc needs exactly one HRI string")
	}
	if err := gs1Only(rest[0]); err != nil {
		return "", 2, err
	}
	els, f := parseHRI(strings.TrimSpace(rest[0]))
	if f != nil {
		return fmt.Sprintf("%s %s: %s\n", f.Rule, f.Severity(), f.Message), 1, nil
	}
	return buildAIDC(els) + "\n", 0, nil
}

func cmdHRI(rest []string, stderr io.Writer) (string, int, error) {
	if len(rest) != 1 {
		return "", 2, errors.New("hri needs exactly one PAYLOAD string")
	}
	if err := gs1Only(rest[0]); err != nil {
		return "", 2, err
	}
	a := parseAIDC(rest[0])
	for _, f := range a.Parse {
		fmt.Fprintf(stderr, "%s %s: %s\n", f.Rule, f.Severity(), f.Message)
	}
	if !a.OK {
		return "", 1, nil
	}
	return buildHRI(a.Elements) + "\n", exitCode(anyError(a.Parse)), nil
}

// demo runs each command on built-in samples. It always exits 0.
func demo(stderr io.Writer) string {
	o := Opts{RefYear: 2026, AllowRestricted: true}
	var b strings.Builder
	b.WriteString("udicheck demo (options: --ref-year 2026 --allow-restricted)\n")
	payloads := []string{
		"]d201020000000000151728113010DEMO-LOT-1001<GS>21DEMO-SN-0001",
		"+A999DEMO10010/$$3281130DEMOLOT1001/SDEMOSN0001T",
		"=/A9999DEMO10T0001=,000001=>028334&,1000000DEMOLOT00001",
	}
	for _, p := range payloads {
		fmt.Fprintf(&b, "\n$ udicheck parse --aidc '%s'\n", p)
		ag, _ := detectAgency(p)
		out, _ := parseReport(p, ag, true, false, o)
		b.WriteString(out)
	}
	hri := "(01)02000000000015(17)281130(10)DEMO-LOT-1001(21)DEMO-SN-0001"
	for _, c := range [][2]string{{"aidc", hri}, {"hri", payloads[0]}} {
		fmt.Fprintf(&b, "\n$ udicheck %s '%s'\n", c[0], c[1])
		if out, _, err := run(c[:], stderr); err != nil {
			fmt.Fprintf(&b, "error: %v\n", err)
		} else {
			b.WriteString(out)
		}
	}
	b.WriteString("\n$ udicheck check samples/labels.lbl\n")
	if recs, err := parseFile(sampleLabels); err != nil {
		fmt.Fprintf(&b, "error: %v\n", err)
	} else {
		out, _ := report(recs, o, false)
		b.WriteString(out)
	}
	return b.String()
}
