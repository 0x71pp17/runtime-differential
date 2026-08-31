package history

import (
	"path/filepath"
	"testing"
)

func entry(evm, evmVal, mv string) Entry {
	return Entry{
		TakenAt: "2026-01-01T00:00:00Z", EVMVersion: "forge 1.0", MoveVersion: "aptos 1.0",
		EVM: evm, EVMValue: evmVal, Move: mv,
	}
}

func TestFirstReadingIsRecordedWithoutBeingAChange(t *testing.T) {
	f := &File{Entries: map[string][]Entry{}}
	ch, added := f.Record("p", entry("completed", "0", "halted"))
	if !added {
		t.Fatal("the first reading for a probe must be recorded")
	}
	if ch != nil {
		t.Error("the first reading has nothing to differ from, so it is not a change")
	}
}

func TestIdenticalReadingsDoNotAccumulate(t *testing.T) {
	f := &File{Entries: map[string][]Entry{}}
	e := entry("completed", "0", "halted")
	f.Record("p", e)

	// Same observation, later run, different toolchain build. The record is of
	// what was observed, not of how often the harness ran, so this adds nothing.
	later := e
	later.TakenAt = "2026-06-01T00:00:00Z"
	later.EVMVersion = "forge 2.0"
	ch, added := f.Record("p", later)
	if added || ch != nil {
		t.Error("an unchanged reading should neither be appended nor reported")
	}
	if n := len(f.Entries["p"]); n != 1 {
		t.Errorf("expected 1 entry, got %d", n)
	}
}

func TestChangedOutcomeIsReportedAndAppended(t *testing.T) {
	f := &File{Entries: map[string][]Entry{}}
	f.Record("p", entry("completed", "0", "halted"))
	ch, added := f.Record("p", entry("halted", "", "halted"))
	if !added || ch == nil {
		t.Fatal("a changed reading must be recorded and reported")
	}
	if ch.Previous.EVM != "completed" || ch.Current.EVM != "halted" {
		t.Errorf("change should carry both sides: %+v", ch)
	}
	if n := len(f.Entries["p"]); n != 2 {
		t.Errorf("expected 2 entries, got %d", n)
	}
}

func TestChangedValueAloneCounts(t *testing.T) {
	// Both runs completed, but produced different values. That is a change: an
	// outcome-only comparison would call these identical and lose it.
	f := &File{Entries: map[string][]Entry{}}
	f.Record("p", entry("completed", "0", "completed"))
	ch, added := f.Record("p", entry("completed", "1", "completed"))
	if !added || ch == nil {
		t.Fatal("a changed value is a changed reading")
	}
}

func TestMissingFileIsNotAnError(t *testing.T) {
	// A new probe set has no history. That is a starting point, not a fault.
	f, err := Load(filepath.Join(t.TempDir(), "absent.json"))
	if err != nil {
		t.Fatalf("loading an absent record should succeed: %v", err)
	}
	if f.Entries == nil {
		t.Error("Entries must be usable after loading an absent record")
	}
}

func TestSaveThenLoadPreservesSequence(t *testing.T) {
	path := filepath.Join(t.TempDir(), "readings.json")
	f := &File{Entries: map[string][]Entry{}}
	f.Record("p", entry("completed", "0", "halted"))
	f.Record("p", entry("halted", "", "halted"))
	if err := f.Save(path); err != nil {
		t.Fatal(err)
	}

	back, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	got := back.Entries["p"]
	if len(got) != 2 || got[0].EVM != "completed" || got[1].EVM != "halted" {
		t.Errorf("sequence did not survive a round trip: %+v", got)
	}
}

func TestSameIgnoresWhenAndWhoTookTheReading(t *testing.T) {
	a := entry("completed", "0", "halted")
	b := a
	b.TakenAt = "2030-01-01T00:00:00Z"
	b.MoveVersion = "aptos 99"
	if !a.Same(b) {
		t.Error("timestamp and tool version must not make two readings differ")
	}
}

func TestChargeRecordedOnlyWhenItChanges(t *testing.T) {
	f := &File{}
	c := ChargeEntry{TakenAt: "2026-01-01T00:00:00Z", Version: "aptos 1.0", Gas: 100}

	if ch, added := f.RecordCharge("buffer/move/1024", c); !added || ch != nil {
		t.Fatal("the first charge must be recorded and is not a change")
	}
	// Same charge, later run: nothing to say.
	later := c
	later.TakenAt = "2026-06-01T00:00:00Z"
	if ch, added := f.RecordCharge("buffer/move/1024", later); added || ch != nil {
		t.Error("an unchanged charge should neither be appended nor reported")
	}
	// A gas schedule change is exactly what this is for.
	moved := c
	moved.Gas = 120
	moved.Version = "aptos 2.0"
	ch, added := f.RecordCharge("buffer/move/1024", moved)
	if !added || ch == nil {
		t.Fatal("a changed charge must be recorded and reported")
	}
	if ch.Previous.Gas != 100 || ch.Current.Gas != 120 {
		t.Errorf("change should carry both charges: %+v", ch)
	}
}

func TestChargeHistorySurvivesRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "readings.json")
	f := &File{}
	f.RecordCharge("buffer/move/1024", ChargeEntry{Gas: 100})
	f.RecordCharge("buffer/move/1024", ChargeEntry{Gas: 120})
	if err := f.Save(path); err != nil {
		t.Fatal(err)
	}
	back, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := back.Charges["buffer/move/1024"]; len(got) != 2 || got[1].Gas != 120 {
		t.Errorf("charge sequence did not survive: %+v", got)
	}
}
