// Command differ runs the same operation on two runtimes and reports what each
// one did.
//
// It records no expectations. probes.json names an assertion-free test per
// runtime; running it produces an observation, "completed" or "halted", and the
// harness prints the pair. If a runtime changes behaviour between one release
// and the next, the reading changes and nothing has to be corrected here first.
// That is the point: a differential harness that encodes what its author
// believed can only ever confirm or contradict the author.
//
// The comparison is of outcomes, not costs. Gas on the EVM and gas units on
// Aptos are denominated in unrelated things, so comparing their magnitudes
// would produce a number that looks meaningful and is not.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"text/tabwriter"
	"time"

	"github.com/0x71pp17/runtime-differential/internal/history"
	"github.com/0x71pp17/runtime-differential/internal/runtimes"
)

type target struct {
	Test string `json:"test"`
}

type probe struct {
	ID        string `json:"id"`
	Operation string `json:"operation"`
	EVM       target `json:"evm"`
	Move      target `json:"move"`
}

type manifest struct {
	Probes []probe `json:"probes"`
}

// observation is what a runtime was seen to do, not what it was supposed to do.
type observation string

const (
	completed observation = "completed"
	halted    observation = "halted"
	notRun    observation = "not run"
)

func observe(res runtimes.Results, test string) (observation, string, string) {
	o, seen := res[test]
	switch {
	case !seen:
		return notRun, "", ""
	case o.Completed:
		return completed, o.Detail, o.Value
	default:
		return halted, o.Detail, o.Value
	}
}

type reading struct {
	Probe     string      `json:"probe"`
	Operation string      `json:"operation"`
	EVM       observation `json:"evm"`
	// Detail is the runtime's own account of what happened, verbatim. A
	// runtime's wording is data; paraphrasing it here would substitute this
	// harness's vocabulary for the runtime's own.
	EVMDetail  string      `json:"evm_detail,omitempty"`
	EVMValue   string      `json:"evm_value,omitempty"`
	Move       observation `json:"move"`
	MoveDetail string      `json:"move_detail,omitempty"`
	MoveValue  string      `json:"move_value,omitempty"`
	Same       bool        `json:"same"`
	Readable   bool        `json:"readable"`
}

func main() {
	root := flag.String("root", ".", "repository root containing probes.json and probes/")
	forgeBin := flag.String("forge", "forge", "path to the forge binary")
	aptosBin := flag.String("aptos", "aptos", "path to the aptos binary")
	jsonOut := flag.Bool("json", false, "emit readings as JSON instead of a table")
	histPath := flag.String("history", "readings.json", "file recording readings over time")
	noRecord := flag.Bool("no-record", false, "read and compare against history without writing to it")
	flag.Parse()

	man, err := loadManifest(filepath.Join(*root, "probes.json"))
	if err != nil {
		fail(err)
	}

	evm, evmVersion, err := runtimes.RunEVM(*forgeBin, filepath.Join(*root, "probes", "evm"))
	if err != nil {
		fail(fmt.Errorf("evm runtime: %w", err))
	}
	mv, moveVersion, err := runtimes.RunMove(*aptosBin, filepath.Join(*root, "probes", "move"))
	if err != nil {
		fail(fmt.Errorf("move runtime: %w", err))
	}

	var readings []reading
	differing, unreadable := 0, 0

	for _, p := range man.Probes {
		r := reading{Probe: p.ID, Operation: p.Operation}
		r.EVM, r.EVMDetail, r.EVMValue = observe(evm, p.EVM.Test)
		r.Move, r.MoveDetail, r.MoveValue = observe(mv, p.Move.Test)
		r.Readable = r.EVM != notRun && r.Move != notRun
		// Two runtimes that both completed but produced different values have
		// not agreed, even though both finished.
		r.Same = r.Readable && r.EVM == r.Move && r.EVMValue == r.MoveValue

		if !r.Readable {
			unreadable++
		} else if !r.Same {
			differing++
		}
		readings = append(readings, r)
	}

	sort.Slice(readings, func(i, j int) bool { return readings[i].Probe < readings[j].Probe })

	// Compare this run against the record, then extend it. A runtime is allowed
	// to change; the record is how that becomes visible instead of silently
	// becoming the new normal.
	hist, err := history.Load(*histPath)
	if err != nil {
		fail(err)
	}
	taken := time.Now().UTC().Format(time.RFC3339)
	var changes []*history.Change
	dirty := false
	for _, r := range readings {
		if !r.Readable {
			continue
		}
		e := history.Entry{
			TakenAt: taken, EVMVersion: evmVersion, MoveVersion: moveVersion,
			EVM: string(r.EVM), EVMValue: r.EVMValue,
			Move: string(r.Move), MoveValue: r.MoveValue,
		}
		ch, added := hist.Record(r.Probe, e)
		dirty = dirty || added
		if ch != nil {
			changes = append(changes, ch)
		}
	}
	if dirty && !*noRecord {
		if err := hist.Save(*histPath); err != nil {
			fail(err)
		}
	}

	if *jsonOut {
		out, _ := json.MarshalIndent(map[string]any{
			"taken_at":     time.Now().UTC().Format(time.RFC3339),
			"evm_version":  evmVersion,
			"move_version": moveVersion,
			"readings":     readings,
			"changes":      changesJSON(changes),
			"differing":    differing,
			"unreadable":   unreadable,
		}, "", "  ")
		fmt.Println(string(out))
	} else {
		report(readings, differing, unreadable, evmVersion, moveVersion)
		reportChanges(changes, *histPath)
	}

	// A difference between runtimes is a reading, not a fault, so it does not
	// affect the exit status. A probe that could not be read is a fault: the
	// wiring is wrong and the table above is incomplete.
	if unreadable > 0 {
		os.Exit(1)
	}
}

func report(readings []reading, differing, unreadable int, evmVersion, moveVersion string) {
	// A reading is only meaningful alongside what produced it and when.
	fmt.Printf("taken %s\n  EVM:    %s\n  MoveVM: %s\n\n",
		time.Now().UTC().Format(time.RFC3339), evmVersion, moveVersion)

	w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, "PROBE\tEVM\tMOVEVM\t")
	for _, r := range readings {

		mark := ""
		switch {
		case !r.Readable:
			mark = "  <- could not be read"
		case !r.Same:
			mark = "  <- differs"
		}
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\n",
			r.Probe, withValue(r.EVM, r.EVMValue), withValue(r.Move, r.MoveValue), mark)
	}
	w.Flush()
	fmt.Printf("\n%d probes read, %d differ between runtimes\n", len(readings)-unreadable, differing)
	for _, r := range readings {
		if r.Readable && !r.Same {
			fmt.Printf("\n%s\n  operation: %s\n  EVM:       %s%s\n  MoveVM:    %s%s\n",
				r.Probe, r.Operation,
				withValue(r.EVM, r.EVMValue), detailSuffix(r.EVMDetail),
				withValue(r.Move, r.MoveValue), detailSuffix(r.MoveDetail))
		}
	}
}

// reportChanges prints any probe whose reading differs from the previous one on
// record, showing both so the change itself is the output.
func reportChanges(changes []*history.Change, path string) {
	if len(changes) == 0 {
		return
	}
	fmt.Printf("\n%d reading(s) changed since the last entry in %s\n", len(changes), path)
	for _, c := range changes {
		fmt.Printf("\n%s\n  was (%s):  %s\n  now (%s):  %s\n",
			c.Probe, c.Previous.TakenAt, c.Previous, c.Current.TakenAt, c.Current)
	}
}

func changesJSON(changes []*history.Change) []map[string]any {
	out := make([]map[string]any, 0, len(changes))
	for _, c := range changes {
		out = append(out, map[string]any{
			"probe": c.Probe, "previous": c.Previous, "current": c.Current,
		})
	}
	return out
}

// withValue shows what the operation produced alongside whether it finished.
func withValue(o observation, v string) string {
	if v == "" {
		return string(o)
	}
	return string(o) + " -> " + v
}

// detailSuffix appends the runtime's own words, unedited.
func detailSuffix(d string) string {
	if d == "" {
		return ""
	}
	return "  (" + d + ")"
}

func loadManifest(path string) (*manifest, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var m manifest
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, fmt.Errorf("parsing %s: %w", path, err)
	}
	if len(m.Probes) == 0 {
		return nil, fmt.Errorf("%s declares no probes", path)
	}
	return &m, nil
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "differ:", err)
	os.Exit(2)
}
