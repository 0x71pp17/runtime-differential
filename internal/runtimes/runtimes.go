// Package runtimes drives each toolchain and reports, per test name, whether
// the recorded behaviour still holds.
//
// Both drivers deliberately tolerate a non-zero exit from the tool: a failing
// test is a result to report, not an error to abort on. They return an error
// only when the tool could not be run or its output could not be understood,
// because those two cases must never be mistaken for "the test failed".
package runtimes

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// stage copies a probe directory to a scratch location before the toolchain
// runs. Both toolchains write build output next to the sources they compile,
// and that output must not land in the repository: it is large, it is derived,
// and an interrupted run would leave it behind. Staging also means two probe
// runs cannot corrupt each other's artifacts.
func stage(dir string) (string, func(), error) {
	tmp, err := os.MkdirTemp("", "differ-")
	if err != nil {
		return "", func() {}, err
	}
	cleanup := func() { os.RemoveAll(tmp) }
	dst := filepath.Join(tmp, filepath.Base(dir))
	if err := copyTree(dir, dst); err != nil {
		cleanup()
		return "", func() {}, err
	}
	return dst, cleanup, nil
}

func copyTree(src, dst string) error {
	return filepath.Walk(src, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if info.IsDir() {
			// Build output and VCS metadata are derived; never stage them.
			switch info.Name() {
			case "build", "out", "cache", ".git":
				if rel != "." {
					return filepath.SkipDir
				}
			}
			return os.MkdirAll(target, 0o755)
		}
		if !info.Mode().IsRegular() {
			return nil
		}
		in, err := os.Open(path)
		if err != nil {
			return err
		}
		defer in.Close()
		out, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, info.Mode())
		if err != nil {
			return err
		}
		defer out.Close()
		_, err = io.Copy(out, in)
		return err
	})
}

// Observation is what a runtime did when it ran a probe. Detail carries the
// runtime's own description, verbatim and unedited, because a runtime's wording
// is itself data and normalising it away would discard the reason.
type Observation struct {
	Completed bool
	Detail    string
	// Value is what the operation produced, when the probe reported one, in
	// the runtime's own rendering. Empty means the probe emitted nothing, which
	// is recorded as-is rather than inferred.
	Value string
}

// Results maps a test name to what the runtime did.
type Results map[string]Observation

// RunEVM executes `forge test --json` in dir and returns per-test results.
func RunEVM(bin, dir string) (Results, string, error) {
	work, cleanup, err := stage(dir)
	if err != nil {
		return nil, "", fmt.Errorf("staging %s: %w", dir, err)
	}
	defer cleanup()

	cmd := exec.Command(bin, "test", "-vv", "--json")
	cmd.Dir = work
	out, err := cmd.Output() //nolint:errcheck // a failing test is a result, not an error
	if len(out) == 0 {
		return nil, "", fmt.Errorf("%s produced no output in %s: %w", bin, dir, err)
	}

	// forge emits: {"<file>:<contract>": {"test_results": {"name()": {"status": "Success"}}}}
	var suites map[string]struct {
		TestResults map[string]struct {
			Status string  `json:"status"`
			Reason *string `json:"reason"`
			Logs   []struct {
				Data string `json:"data"`
			} `json:"logs"`
		} `json:"test_results"`
	}
	// forge may print progress lines before the JSON object; take the last line
	// that parses rather than assuming the whole stream is JSON.
	var parsed bool
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "{") {
			continue
		}
		if json.Unmarshal([]byte(line), &suites) == nil {
			parsed = true
		}
	}
	if !parsed {
		return nil, "", fmt.Errorf("could not parse forge --json output from %s", dir)
	}

	res := Results{}
	for _, suite := range suites {
		for name, tr := range suite.TestResults {
			o := Observation{Completed: tr.Status == "Success"}
			if n := len(tr.Logs); n > 0 {
				o.Value = decodeLastWord(tr.Logs[n-1].Data)
			}
			if tr.Reason != nil {
				o.Detail = *tr.Reason
			}
			res[strings.TrimSuffix(name, "()")] = o
		}
	}
	if len(res) == 0 {
		return nil, "", fmt.Errorf("forge reported no tests in %s", dir)
	}
	return res, toolVersion(bin, "--version"), nil
}

var moveLine = regexp.MustCompile(`^\[\s*(PASS|FAIL)\s*\]\s+\S+::\S+::(\S+)`)

// RunMove executes `aptos move test` in dir and returns per-test results.
func RunMove(bin, dir string) (Results, string, error) {
	work, cleanup, err := stage(dir)
	if err != nil {
		return nil, "", fmt.Errorf("staging %s: %w", dir, err)
	}
	defer cleanup()

	cmd := exec.Command(bin, "move", "test", "--language-version", "2.4")
	cmd.Dir = work
	out, err := cmd.CombinedOutput()
	if len(out) == 0 {
		return nil, "", fmt.Errorf("%s produced no output in %s: %w", bin, dir, err)
	}

	text := stripANSI(string(out))

	// Values are attributed by the label the probe printed, not by position.
	// The test runner interleaves output across tests, so a value can appear
	// after the result line of the test that produced it; crediting it to
	// whichever result came next produced readings that changed between runs of
	// unchanged code.
	values := moveReportedValues(text)

	res := Results{}
	claimed := map[string]bool{}
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if m := moveLine.FindStringSubmatch(line); m != nil {
			test := m[2]
			o := Observation{Completed: m[1] == "PASS"}
			if v, ok := values[test]; ok {
				o.Value = v
				claimed[test] = true
			}
			if !o.Completed {
				o.Detail = moveFailureDetail(text, test)
			}
			res[test] = o
		}
	}

	// A reported value whose label matches no test is a wiring mistake: the probe
	// printed something under a name nothing will look up, so the reading
	// silently loses a value and looks like a runtime that produced none.
	var orphans []string
	for label := range values {
		if !claimed[label] {
			orphans = append(orphans, label)
		}
	}
	if len(orphans) > 0 {
		sort.Strings(orphans)
		return nil, "", fmt.Errorf(
			"value(s) reported under label(s) matching no test: %s; the label must match the test name",
			strings.Join(orphans, ", "))
	}

	if len(res) == 0 {
		return nil, "", fmt.Errorf("no test results found in aptos output from %s", dir)
	}
	return res, toolVersion(bin, "--version"), nil
}

// toolVersion records which build produced a reading. Results are only
// meaningful alongside the version that produced them, since a runtime's
// answers are allowed to change between releases.
func toolVersion(bin string, args ...string) string {
	out, err := exec.Command(bin, args...).CombinedOutput()
	if err != nil && len(out) == 0 {
		return "unknown"
	}
	for _, line := range strings.Split(stripANSI(string(out)), "\n") {
		if line = strings.TrimSpace(line); line != "" {
			return line
		}
	}
	return "unknown"
}

var ansi = regexp.MustCompile(`\x1b\[[0-9;]*[a-zA-Z]`)

func stripANSI(s string) string { return ansi.ReplaceAllString(s, "") }

// moveFailureDetail extracts the runtime's own description of why a test
// halted. Returns an empty string when the output does not carry one, which is
// reported as-is rather than filled in with a guess.
//
// The aptos test runner prints failures as boxed blocks keyed by a header line
// containing the bare test name, then explains the cause inside the box. The
// explanation is captured verbatim rather than mapped onto a vocabulary of this
// harness's choosing: a runtime saying "Addition overflow" and a runtime saying
// "panic: arithmetic underflow or overflow (0x11)" are telling you different
// things, and flattening both to one word discards the difference.
func moveFailureDetail(text, test string) string {
	block := moveFailureBlock(text, test)
	if block == "" {
		return ""
	}
	if m := moveGave.FindStringSubmatch(block); m != nil {
		return collapse(m[1])
	}
	if m := moveMessage.FindStringSubmatch(block); m != nil {
		return collapse(m[1])
	}
	return ""
}

// moveFailureBlock returns the text between this test's box header and the end
// of its box, or an empty string if there is no such block.
func moveFailureBlock(text, test string) string {
	header := regexp.MustCompile(`(?m)^┌──\s+` + regexp.QuoteMeta(test) + `\s+─+`)
	loc := header.FindStringIndex(text)
	if loc == nil {
		return ""
	}
	rest := text[loc[1]:]
	if end := strings.Index(rest, "└──"); end >= 0 {
		rest = rest[:end]
	}
	// Strip the box drawing so the captured wording is the runtime's, not the
	// renderer's.
	var b strings.Builder
	for _, line := range strings.Split(rest, "\n") {
		b.WriteString(strings.TrimLeft(line, "│ \t"))
		b.WriteString(" ")
	}
	return b.String()
}

var (
	// "...but it gave an arithmetic error with error message: "Addition overflow". Error originating in..."
	moveGave = regexp.MustCompile(`but it gave (.*?)\.\s+Error originating`)
	// Fallback for shapes that do not use the phrasing above.
	moveMessage = regexp.MustCompile(`error message:\s*("[^"]*")`)
)

// collapse folds the runtime's message onto one line without changing its
// words, since the box renderer wraps and indents.
func collapse(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

// decodeLastWord reads the final 32-byte word of an event's data as an
// unsigned integer. Probes emit exactly one value, so the last word is it.
// Returns an empty string when the data cannot be read that way, rather than
// reporting a number that was not there.
func decodeLastWord(data string) string {
	h := strings.TrimPrefix(data, "0x")
	if len(h) < 64 {
		return ""
	}
	n, ok := new(big.Int).SetString(h[len(h)-64:], 16)
	if !ok {
		return ""
	}
	return n.String()
}

// moveDebugLine matches what the Move test runner prints for a debug value.
// The payload is a hex-encoded byte string of the form "<probe>=<value>".
var moveDebugLine = regexp.MustCompile(`(?m)^\s*\[debug\]\s*0x([0-9a-fA-F]+)\s*$`)

// moveReportedValues decodes every reported value in a run, keyed by the label
// the probe printed. A line that does not decode to a labelled value is skipped
// rather than guessed at.
func moveReportedValues(text string) map[string]string {
	out := map[string]string{}
	for _, m := range moveDebugLine.FindAllStringSubmatch(text, -1) {
		raw, err := hex.DecodeString(m[1])
		if err != nil {
			continue
		}
		label, value, found := strings.Cut(string(raw), "=")
		if !found || label == "" {
			continue
		}
		out[label] = value
	}
	return out
}
