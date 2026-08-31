// Package history keeps a record of past readings so that a change in a
// runtime's behaviour is visible as a change, rather than only as whatever the
// latest run happens to say.
//
// Nothing here is an expectation. A stored reading is what was observed on a
// date, by a named toolchain version. When a new reading differs from the last
// one, that is reported as a change with both sides shown, and the new reading
// is appended. The record grows; it is never rewritten to match the present.
package history

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"sort"
)

// Entry is one probe's reading at one point in time.
type Entry struct {
	TakenAt     string `json:"taken_at"`
	EVMVersion  string `json:"evm_version"`
	MoveVersion string `json:"move_version"`
	EVM         string `json:"evm"`
	EVMValue    string `json:"evm_value,omitempty"`
	Move        string `json:"move"`
	MoveValue   string `json:"move_value,omitempty"`
}

// Same reports whether two entries record the same observation, ignoring when
// they were taken and which build took them.
func (e Entry) Same(o Entry) bool {
	return e.EVM == o.EVM && e.EVMValue == o.EVMValue &&
		e.Move == o.Move && e.MoveValue == o.MoveValue
}

func (e Entry) String() string {
	f := func(o, v string) string {
		if v == "" {
			return o
		}
		return o + " -> " + v
	}
	return fmt.Sprintf("EVM %s, MoveVM %s", f(e.EVM, e.EVMValue), f(e.Move, e.MoveValue))
}

// File is the on-disk record, keyed by probe id.
type File struct {
	Entries map[string][]Entry `json:"entries"`
	// Charges is the same idea for metering: keyed by "workload/runtime/size",
	// so a gas schedule changing under a workload is visible as a change rather
	// than as a number that quietly became different.
	Charges map[string][]ChargeEntry `json:"charges,omitempty"`
}

// ChargeEntry is what a runtime charged for one workload at one input size, at
// one point in time. Elapsed time is deliberately not compared: it is a
// wall-clock sample and would report a change on every run.
type ChargeEntry struct {
	TakenAt string `json:"taken_at"`
	Version string `json:"version"`
	Gas     int64  `json:"gas"`
}

// ChargeChange is a measurement whose charge differs from the one before it.
type ChargeChange struct {
	Key      string
	Previous ChargeEntry
	Current  ChargeEntry
}

// RecordCharge appends a measurement when the charge differs from the most
// recent one for the same workload, runtime and size.
func (f *File) RecordCharge(key string, e ChargeEntry) (*ChargeChange, bool) {
	if f.Charges == nil {
		f.Charges = map[string][]ChargeEntry{}
	}
	past := f.Charges[key]
	if len(past) == 0 {
		f.Charges[key] = append(past, e)
		return nil, true
	}
	last := past[len(past)-1]
	if last.Gas == e.Gas {
		return nil, false
	}
	f.Charges[key] = append(past, e)
	return &ChargeChange{Key: key, Previous: last, Current: e}, true
}

// Change is a probe whose latest reading differs from the one before it.
type Change struct {
	Probe    string
	Previous Entry
	Current  Entry
}

// Load reads the record. A missing file is not an error: the first run of a
// new probe set has no history and should not be made to look like a fault.
func Load(path string) (*File, error) {
	raw, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return &File{Entries: map[string][]Entry{}, Charges: map[string][]ChargeEntry{}}, nil
	}
	if err != nil {
		return nil, err
	}
	var f File
	if err := json.Unmarshal(raw, &f); err != nil {
		return nil, fmt.Errorf("parsing %s: %w", path, err)
	}
	if f.Entries == nil {
		f.Entries = map[string][]Entry{}
	}
	if f.Charges == nil {
		f.Charges = map[string][]ChargeEntry{}
	}
	return &f, nil
}

// Record appends an entry for a probe when it differs from the most recent one,
// and reports the change. An identical reading is not appended: the record is
// of changes, not of how often the harness was run.
func (f *File) Record(probe string, e Entry) (*Change, bool) {
	past := f.Entries[probe]
	if len(past) == 0 {
		f.Entries[probe] = append(past, e)
		return nil, true
	}
	last := past[len(past)-1]
	if last.Same(e) {
		return nil, false
	}
	f.Entries[probe] = append(past, e)
	return &Change{Probe: probe, Previous: last, Current: e}, true
}

// Save writes the record back, with probes in a stable order so a diff of the
// file shows what changed rather than a reshuffle.
func (f *File) Save(path string) error {
	keys := make([]string, 0, len(f.Entries))
	for k := range f.Entries {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	raw, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(raw, '\n'), 0o644)
}
