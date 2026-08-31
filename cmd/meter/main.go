// Command meter reports what each runtime charged for the same workload across
// a range of input sizes.
//
// It prints the charges and the change between adjacent sizes. It does not name
// a shape, fit a curve, or divide one runtime's total by the other's: the units
// are unrelated, and the reader is better placed than this tool to decide what
// the movement means.
//
// No public network is involved. The EVM side runs in process under forge, with
// no node and no RPC. The Move side needs a chain, because gas is only reported
// for a committed transaction, so this command starts a throwaway local network
// on the loopback interface, publishes the workload package to it, runs each
// call, and deletes the network afterwards. It is not devnet, testnet, or
// mainnet. Expect minutes rather than seconds.
//
// Gas figures therefore come from the local genesis gas schedule and forge's
// configured EVM version, not from whatever any public network is running today.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"text/tabwriter"
	"time"

	"github.com/0x71pp17/runtime-differential/internal/history"
	"github.com/0x71pp17/runtime-differential/internal/metering"
)

type workload struct {
	ID        string  `json:"id"`
	Operation string  `json:"operation"`
	Sizes     []int64 `json:"sizes"`
	EVM       struct {
		TestPrefix string `json:"test_prefix"`
	} `json:"evm"`
	Move struct {
		Module   string `json:"module"`
		Function string `json:"function"`
	} `json:"move"`
}

type manifest struct {
	Workloads []workload `json:"workloads"`
}

func main() {
	root := flag.String("root", ".", "repository root containing meter.json and probes/meter/")
	forgeBin := flag.String("forge", "forge", "path to the forge binary")
	aptosBin := flag.String("aptos", "aptos", "path to the aptos binary")
	maxGas := flag.Int64("max-gas", 100000, "gas ceiling for each Move transaction")
	skipMove := flag.Bool("skip-move", false, "measure the EVM only, without starting a node")
	jsonOut := flag.Bool("json", false, "emit measurements as JSON instead of a table")
	histPath := flag.String("history", "readings.json", "file recording charges over time")
	noRecord := flag.Bool("no-record", false, "compare against history without writing to it")
	flag.Parse()

	man, err := loadManifest(filepath.Join(*root, "meter.json"))
	if err != nil {
		fail(err)
	}

	evmVersion := metering.ToolVersion(*forgeBin, "--version")
	moveVersion := "not measured"
	if !*skipMove {
		moveVersion = metering.ToolVersion(*aptosBin, "--version")
	}

	var node *metering.Node
	if !*skipMove {
		work, err := os.MkdirTemp("", "meter-")
		if err != nil {
			fail(err)
		}
		defer os.RemoveAll(work)

		fmt.Fprintln(os.Stderr, "starting a local network for the Move measurements...")
		node, err = metering.StartNode(*aptosBin, work)
		if err != nil {
			fail(err)
		}
		defer node.Stop()

		if err := node.Publish(filepath.Join(*root, "probes", "meter", "move")); err != nil {
			fail(err)
		}
	}

	type result struct {
		Workload  string            `json:"workload"`
		Operation string            `json:"operation"`
		Series    []metering.Series `json:"series"`
	}
	var results []result

	for _, w := range man.Workloads {
		r := result{Workload: w.ID, Operation: w.Operation}

		evm, err := metering.MeasureEVM(*forgeBin,
			filepath.Join(*root, "probes", "meter", "evm"), w.EVM.TestPrefix, w.Sizes)
		if err != nil {
			fail(fmt.Errorf("workload %s: %w", w.ID, err))
		}
		r.Series = append(r.Series, evm)

		if node != nil {
			r.Series = append(r.Series,
				node.MeasureMove(w.Move.Module, w.Move.Function, w.Sizes, *maxGas))
		}
		results = append(results, r)
	}

	// Compare the charges against the record and extend it. Elapsed time is
	// deliberately excluded: it is a wall-clock sample and would report a
	// change on every run, drowning the changes that mean something.
	hist, err := history.Load(*histPath)
	if err != nil {
		fail(err)
	}
	taken := time.Now().UTC().Format(time.RFC3339)
	var changes []*history.ChargeChange
	dirty := false
	for _, r := range results {
		for _, s := range r.Series {
			version := evmVersion
			if s.Runtime != "EVM" {
				version = moveVersion
			}
			for _, c := range s.Charges {
				key := fmt.Sprintf("%s/%s/%d", r.Workload, s.Runtime, c.Size)
				ch, added := hist.RecordCharge(key,
					history.ChargeEntry{TakenAt: taken, Version: version, Gas: c.Gas})
				dirty = dirty || added
				if ch != nil {
					changes = append(changes, ch)
				}
			}
		}
	}
	if dirty && !*noRecord {
		if err := hist.Save(*histPath); err != nil {
			fail(err)
		}
	}

	if *jsonOut {
		out, _ := json.MarshalIndent(map[string]any{
			"taken_at": taken,
			"results":  results,
			"changes":  chargeChangesJSON(changes),
		}, "", "  ")
		fmt.Println(string(out))
		return
	}

	fmt.Printf("taken %s\n  EVM:    %s\n  MoveVM: %s\n", taken, evmVersion, moveVersion)
	for _, r := range results {
		fmt.Printf("\n%s: %s\n", r.Workload, r.Operation)
		for _, s := range r.Series {
			printSeries(s)
		}
	}
	fmt.Println("\nCharges are per runtime and are not comparable between them.")
	fmt.Println("Elapsed is one wall-clock sample per size, on this machine, and is noisy.")
	fmt.Println("No public network was used: the EVM ran in process, and Move ran on a")
	fmt.Println("throwaway local network started and deleted by this command.")
	reportChargeChanges(changes, *histPath)
}

// printSeries shows, at each size, what the runtime charged and how long it
// actually took.
//
// The last column is the one that can say something about metering: charge per
// millisecond of elapsed execution. A price that tracks the work behind it holds
// that column roughly steady as the input grows. A column that moves says the
// charge and the work are coming apart, in whichever direction it moves.
//
// Elapsed time is a single wall-clock sample on one machine. It is noisy, it is
// not a benchmark, and it should not be compared between machines or between
// runtimes. At the smallest sizes it approaches timer resolution and process
// noise, so those rows carry the least.
func printSeries(s metering.Series) {
	fmt.Printf("\n  %s (%s)\n", s.Runtime, s.Unit)
	w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, "    size\tcharge\tcharge/input\telapsed\telapsed/input\tcharge per ms\t")
	for _, c := range s.Charges {
		elapsed, elapsedPer, perMs := "-", "-", "-"
		if c.ElapsedNS > 0 {
			ms := float64(c.ElapsedNS) / 1e6
			elapsed = fmt.Sprintf("%.3f ms", ms)
			elapsedPer = fmt.Sprintf("%.6f ms", ms/float64(c.Size))
			perMs = fmt.Sprintf("%.1f", float64(c.Gas)/ms)
		}
		fmt.Fprintf(w, "    %d\t%d\t%.4f\t%s\t%s\t%s\t\n",
			c.Size, c.Gas, float64(c.Gas)/float64(c.Size), elapsed, elapsedPer, perMs)
	}
	w.Flush()
	for size, why := range s.Missing {
		fmt.Printf("    %d: not measured (%s)\n", size, why)
	}
}

// reportChargeChanges prints any charge that differs from the previous one on
// record, showing both. A gas schedule that moves under a workload is the thing
// worth noticing here.
func reportChargeChanges(changes []*history.ChargeChange, path string) {
	if len(changes) == 0 {
		return
	}
	fmt.Printf("\n%d charge(s) changed since the last entry in %s\n", len(changes), path)
	for _, c := range changes {
		fmt.Printf("\n%s\n  was (%s, %s):  %d\n  now (%s, %s):  %d\n",
			c.Key, c.Previous.TakenAt, c.Previous.Version, c.Previous.Gas,
			c.Current.TakenAt, c.Current.Version, c.Current.Gas)
	}
}

func chargeChangesJSON(changes []*history.ChargeChange) []map[string]any {
	out := make([]map[string]any, 0, len(changes))
	for _, c := range changes {
		out = append(out, map[string]any{
			"key": c.Key, "previous": c.Previous, "current": c.Current,
		})
	}
	return out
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
	if len(m.Workloads) == 0 {
		return nil, fmt.Errorf("%s declares no workloads", path)
	}
	return &m, nil
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "meter:", err)
	os.Exit(2)
}
