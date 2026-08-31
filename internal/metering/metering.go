// Package metering collects what each runtime charged for the same workload at
// a range of input sizes.
//
// It reports charges and nothing else. It does not fit a curve, name a shape,
// or compare totals between runtimes: EVM gas and Aptos gas units are
// denominated in unrelated things, so a ratio between them would be a number
// with no meaning. What the output supports is reading how each runtime's own
// charge moves as the input grows.
//
// It also does not claim anything about real work. Charged cost is measured
// here; actual cost is not, so nothing in this package can establish that a
// runtime is mispricing an operation.
package metering

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Charge is one measurement: what a runtime charged for one input size, and
// how long it actually took.
//
// ElapsedNS is wall-clock execution time, taken once, on whatever machine ran
// the harness. It is not a benchmark and does not survive comparison between
// machines. It is here for one purpose: charged cost and elapsed time can be
// read against each other within a single runtime, which is the only way this
// tool can say anything about whether a price tracks the work behind it.
type Charge struct {
	Size      int64 `json:"size"`
	Gas       int64 `json:"gas"`
	ElapsedNS int64 `json:"elapsed_ns,omitempty"`
}

// Series is a runtime's charges for one workload, ordered by size.
type Series struct {
	Runtime string   `json:"runtime"`
	Unit    string   `json:"unit"`
	Charges []Charge `json:"charges"`
	// Missing records sizes the runtime could not be measured at, with the
	// reason, rather than leaving a gap the reader has to interpret.
	Missing map[int64]string `json:"missing,omitempty"`
}

var ansi = regexp.MustCompile(`\x1b\[[0-9;]*[a-zA-Z]`)

func stripANSI(s string) string { return ansi.ReplaceAllString(s, "") }

// MeasureEVM runs the workload tests and reads the gas forge reports per test.
// Test names carry their input size as a suffix on prefix.
func MeasureEVM(bin, dir, prefix string, sizes []int64) (Series, error) {
	s := Series{Runtime: "EVM", Unit: "gas", Missing: map[int64]string{}}

	cmd := exec.Command(bin, "test", "--json")
	cmd.Dir = dir
	out, _ := cmd.Output()
	if len(out) == 0 {
		return s, fmt.Errorf("%s produced no output in %s", bin, dir)
	}

	var suites map[string]struct {
		TestResults map[string]struct {
			Status   string `json:"status"`
			Duration string `json:"duration"`
			Kind     struct {
				Unit struct {
					Gas int64 `json:"gas"`
				} `json:"Unit"`
			} `json:"kind"`
		} `json:"test_results"`
	}
	var parsed bool
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "{") && json.Unmarshal([]byte(line), &suites) == nil {
			parsed = true
		}
	}
	if !parsed {
		return s, fmt.Errorf("could not parse forge --json output from %s", dir)
	}

	gas := map[string]int64{}
	status := map[string]string{}
	elapsed := map[string]int64{}
	for _, suite := range suites {
		for name, tr := range suite.TestResults {
			n := strings.TrimSuffix(name, "()")
			gas[n] = tr.Kind.Unit.Gas
			status[n] = tr.Status
			elapsed[n] = parseRustDuration(tr.Duration)
		}
	}

	for _, size := range sizes {
		name := fmt.Sprintf("%s%d", prefix, size)
		st, seen := status[name]
		switch {
		case !seen:
			s.Missing[size] = "no test named " + name
		case st != "Success":
			s.Missing[size] = "test did not complete: " + st
		default:
			s.Charges = append(s.Charges, Charge{Size: size, Gas: gas[name], ElapsedNS: elapsed[name]})
		}
	}
	return s, nil
}

// Node is a throwaway local network, started by this harness on the loopback
// interface and deleted when the run ends. It is not devnet, testnet, or
// mainnet, and nothing it does leaves the machine. Its accounts are funded from
// its own faucet with coins that exist only for the life of the run.
//
// It exists because gas is only reported for a committed transaction, so unlike
// the outcome probes, which need no network at all, these measurements need a
// chain to commit against.
//
// One consequence worth carrying into any reading: gas here comes from the gas
// schedule this local genesis ships with, which is not necessarily the schedule
// any public network is running.
type Node struct {
	bin     string
	workDir string
	cmd     *exec.Cmd
	Address string
}

// StartNode brings up a local network and funds an account on it. Everything it
// creates lives under workDir and is discarded with it.
func StartNode(bin, workDir string) (*Node, error) {
	if err := os.MkdirAll(workDir, 0o755); err != nil {
		return nil, err
	}
	logFile, err := os.Create(filepath.Join(workDir, "node.log"))
	if err != nil {
		return nil, err
	}

	cmd := exec.Command(bin, "node", "run-local-testnet",
		"--test-dir", filepath.Join(workDir, "node"), "--force-restart", "--assume-yes")
	cmd.Dir = workDir
	cmd.Stdout, cmd.Stderr = logFile, logFile
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	n := &Node{bin: bin, workDir: workDir, cmd: cmd}

	// Poll the faucet as well as the API: the API comes up first, and creating
	// an account against a faucet that is not yet listening fails.
	ready := false
	for i := 0; i < 120; i++ {
		if reachable("http://127.0.0.1:8080/v1") && reachable("http://127.0.0.1:8081/") {
			ready = true
			break
		}
		time.Sleep(2 * time.Second)
	}
	if !ready {
		n.Stop()
		return nil, fmt.Errorf("local node did not become ready; see %s/node.log", workDir)
	}

	init := exec.Command(bin, "init", "--network", "custom",
		"--rest-url", "http://127.0.0.1:8080", "--faucet-url", "http://127.0.0.1:8081",
		"--assume-yes")
	init.Dir = workDir
	init.Stdin = strings.NewReader("")
	if out, err := init.CombinedOutput(); err != nil {
		n.Stop()
		return nil, fmt.Errorf("account setup failed: %s", strings.TrimSpace(stripANSI(string(out))))
	}

	addr, err := readAddress(filepath.Join(workDir, ".aptos", "config.yaml"))
	if err != nil {
		n.Stop()
		return nil, err
	}
	n.Address = addr

	// The measurements are committed transactions, so the account has to be able
	// to pay for all of them from the local faucet. Simulation needed no
	// balance, which is why this was not required before.
	fund := exec.Command(bin, "account", "fund-with-faucet",
		"--account", addr, "--amount", "1000000000",
		"--url", "http://127.0.0.1:8080", "--faucet-url", "http://127.0.0.1:8081")
	fund.Dir = workDir
	if out, err := fund.CombinedOutput(); err != nil {
		n.Stop()
		return nil, fmt.Errorf("funding failed: %s", lastLines(stripANSI(string(out)), 2))
	}
	return n, nil
}

func (n *Node) Stop() {
	if n.cmd != nil && n.cmd.Process != nil {
		_ = n.cmd.Process.Kill()
		_, _ = n.cmd.Process.Wait()
	}
}

var accountLine = regexp.MustCompile(`(?m)^\s*account:\s*(\S+)`)

func readAddress(path string) (string, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("reading account config: %w", err)
	}
	m := accountLine.FindSubmatch(raw)
	if m == nil {
		return "", fmt.Errorf("no account address in %s", path)
	}
	return string(m[1]), nil
}

// Publish stages the Move package with the node's address filled in and
// publishes it.
func (n *Node) Publish(srcDir string) error {
	pkg := filepath.Join(n.workDir, "pkg")
	if err := copyDir(srcDir, pkg); err != nil {
		return err
	}
	tmpl, err := os.ReadFile(filepath.Join(pkg, "Move.toml.template"))
	if err != nil {
		return err
	}
	manifest := strings.ReplaceAll(string(tmpl), "__ADDRESS__", "0x"+n.Address)
	if err := os.WriteFile(filepath.Join(pkg, "Move.toml"), []byte(manifest), 0o644); err != nil {
		return err
	}
	_ = os.Remove(filepath.Join(pkg, "Move.toml.template"))

	cmd := exec.Command(n.bin, "move", "publish",
		"--skip-fetch-latest-git-deps", "--language-version", "2.4", "--assume-yes")
	cmd.Dir = pkg
	out, err := cmd.CombinedOutput()
	text := stripANSI(string(out))
	if err != nil || !strings.Contains(text, `"success": true`) {
		return fmt.Errorf("publish failed: %s", lastLines(text, 4))
	}
	return nil
}

var (
	gasUsed = regexp.MustCompile(`"gas_used":\s*"?(\d+)`)
	// The benchmark prints both a cold and a warm figure. The warm one is used:
	// the cold figure also measures loading the module, which is not the work
	// the charge is for.
	warmTime = regexp.MustCompile(`Running time \(warm code cache\):\s*(\S+)`)
)

// MeasureMove runs the entry function at each size and reads both what it was
// charged and how long it took. These are committed transactions on the local
// network rather than simulations, because the timing figure is only produced
// for a committed run.
func (n *Node) MeasureMove(module, function string, sizes []int64, maxGas int64) Series {
	s := Series{Runtime: "MoveVM", Unit: "gas units", Missing: map[int64]string{}}
	for _, size := range sizes {
		cmd := exec.Command(n.bin, "move", "run",
			"--function-id", fmt.Sprintf("0x%s::%s::%s", n.Address, module, function),
			"--args", "u64:"+strconv.FormatInt(size, 10),
			"--max-gas", strconv.FormatInt(maxGas, 10),
			"--benchmark", "--assume-yes")
		cmd.Dir = n.workDir
		out, _ := cmd.CombinedOutput()
		text := stripANSI(string(out))

		m := gasUsed.FindStringSubmatch(text)
		if m == nil {
			s.Missing[size] = "no gas reported: " + lastLines(text, 1)
			continue
		}
		g, err := strconv.ParseInt(m[1], 10, 64)
		if err != nil {
			s.Missing[size] = "unreadable gas value " + m[1]
			continue
		}
		if !strings.Contains(text, "Executed successfully") {
			s.Missing[size] = "simulation did not succeed: " + lastLines(text, 1)
			continue
		}
		c := Charge{Size: size, Gas: g}
		if m := warmTime.FindStringSubmatch(text); m != nil {
			c.ElapsedNS = parseGoDuration(m[1])
		}
		s.Charges = append(s.Charges, c)
	}
	return s
}

func reachable(url string) bool {
	return exec.Command("curl", "-s", "-m", "3", "-o", "/dev/null", url).Run() == nil
}

func lastLines(s string, n int) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.TrimSpace(strings.Join(lines, " "))
}

func copyDir(src, dst string) error {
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
			if info.Name() == "build" && rel != "." {
				return filepath.SkipDir
			}
			return os.MkdirAll(target, 0o755)
		}
		if !info.Mode().IsRegular() {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(target, data, info.Mode())
	})
}

// parseGoDuration reads a Go-formatted duration such as "171.749663ms".
// Returns 0 when it cannot be read, so a missing timing is visibly absent
// rather than silently zero-ish.
func parseGoDuration(s string) int64 {
	d, err := time.ParseDuration(strings.TrimSpace(s))
	if err != nil {
		return 0
	}
	return d.Nanoseconds()
}

var rustDurationPart = regexp.MustCompile(`([0-9.]+)(ns|µs|us|ms|s)`)

// parseRustDuration reads the format forge emits, which is a sequence of
// magnitude-and-unit pairs such as "805µs 666ns".
func parseRustDuration(s string) int64 {
	var total float64
	for _, m := range rustDurationPart.FindAllStringSubmatch(s, -1) {
		v, err := strconv.ParseFloat(m[1], 64)
		if err != nil {
			continue
		}
		switch m[2] {
		case "ns":
			total += v
		case "µs", "us":
			total += v * 1e3
		case "ms":
			total += v * 1e6
		case "s":
			total += v * 1e9
		}
	}
	return int64(total)
}

// ToolVersion records which build produced a measurement. A charge is only
// meaningful alongside the version that charged it, since gas schedules and
// EVM versions change between releases.
func ToolVersion(bin string, args ...string) string {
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
