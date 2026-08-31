package runtimes

import "testing"

// Fixtures are verbatim excerpts of what the toolchains actually printed, not
// hand-written approximations. A parser test written against imagined output
// only proves the parser matches the author's imagination, which is how the
// Move detail parser came to return nothing for every probe while looking
// correct.

const aptosFailure = `Running Move unit tests
[ FAIL    ] 0xcafe::arithmetic_test::add_overflow
[ PASS    ] 0xcafe::arithmetic_test::shift_discards_high_bits

Failures in 0xcafe::arithmetic_test:

┌── add_overflow ──────
│ error[E11001]: test failure
│    ┌─ /tmp/probes/move/tests/Arithmetic_test.move:14:17
│    │
│ 14 │         let _ = m + 1;
│    │                 ^^^^^ Test was not expected to error, but it gave an arithmetic error with error message: "Addition overflow". Error originating in the module 000000000000000000000000000000000000000000000000000000000000cafe::arithmetic_test rooted here
│
└──────────────────
`

// Two failure blocks in one run. With a single block, a parser that ignores the
// box boundary looks correct: there is nothing after it to bleed into. This is
// the fixture that distinguishes them.
const aptosTwoFailures = `Failures in 0xcafe::arithmetic_test:

┌── add_overflow ──────
│ error[E11001]: test failure
│    │                 ^^^^^ Test was not expected to error, but it gave an arithmetic error with error message: "Addition overflow". Error originating in the module 0xcafe::arithmetic_test rooted here
│
└──────────────────


┌── division_by_zero ──────
│ error[E11001]: test failure
│    │                 ^^^^^ Test was not expected to error, but it gave an arithmetic error with error message: "Division by zero". Error originating in the module 0xcafe::arithmetic_test rooted here
│
└──────────────────
`

func TestMoveFailureDetailDoesNotBleedBetweenBlocks(t *testing.T) {
	got := moveFailureDetail(aptosTwoFailures, "add_overflow")
	want := `an arithmetic error with error message: "Addition overflow"`
	if got != want {
		t.Errorf("first block:\n got %q\nwant %q", got, want)
	}
	// The second block must be read from its own box, not from the first.
	got = moveFailureDetail(aptosTwoFailures, "division_by_zero")
	want = `an arithmetic error with error message: "Division by zero"`
	if got != want {
		t.Errorf("second block:\n got %q\nwant %q", got, want)
	}
}

// A block that carries no recognisable message, followed by one that does.
// This is what the box boundary is for: without it, a search starting at the
// first block runs on into the second and reports the wrong test's reason,
// which is worse than reporting none.
const aptosFailureWithoutMessage = `Failures in 0xcafe::arithmetic_test:

┌── silent_failure ──────
│ error[E11001]: test failure
│    │                 ^^^^^ Test was not expected to error.
│
└──────────────────


┌── add_overflow ──────
│ error[E11001]: test failure
│    │                 ^^^^^ Test was not expected to error, but it gave an arithmetic error with error message: "Addition overflow". Error originating in the module 0xcafe::arithmetic_test rooted here
│
└──────────────────
`

func TestMoveFailureDetailDoesNotBorrowFromALaterBlock(t *testing.T) {
	if got := moveFailureDetail(aptosFailureWithoutMessage, "silent_failure"); got != "" {
		t.Errorf("a block with no message must report none, got %q", got)
	}
	want := `an arithmetic error with error message: "Addition overflow"`
	if got := moveFailureDetail(aptosFailureWithoutMessage, "add_overflow"); got != want {
		t.Errorf("later block:\n got %q\nwant %q", got, want)
	}
}

func TestMoveFailureDetail(t *testing.T) {
	got := moveFailureDetail(aptosFailure, "add_overflow")
	want := `an arithmetic error with error message: "Addition overflow"`
	if got != want {
		t.Errorf("detail for add_overflow:\n got %q\nwant %q", got, want)
	}
}

func TestMoveFailureDetailAbsent(t *testing.T) {
	// A test that passed has no failure block. An empty string is the correct
	// answer; inventing a plausible one would be worse than saying nothing.
	if got := moveFailureDetail(aptosFailure, "shift_discards_high_bits"); got != "" {
		t.Errorf("expected no detail for a passing test, got %q", got)
	}
	if got := moveFailureDetail(aptosFailure, "no_such_test"); got != "" {
		t.Errorf("expected no detail for an unknown test, got %q", got)
	}
}

func TestDecodeLastWord(t *testing.T) {
	cases := []struct {
		name, data, want string
	}{
		{"single word", "0x" + pad("0"), "0"},
		{"value 42", "0x" + pad("2a"), "42"},
		// Probes emit one value, but events carry earlier words too; the value
		// is the last one.
		{"two words takes the last", "0x" + pad("ff") + pad("7"), "7"},
		{"short data is not a value", "0x1234", ""},
		{"empty", "", ""},
		{"not hex", "0x" + repeat("z", 64), ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := decodeLastWord(c.data); got != c.want {
				t.Errorf("decodeLastWord(%q) = %q, want %q", c.data, got, c.want)
			}
		})
	}
}

func TestStripANSI(t *testing.T) {
	if got := stripANSI("\x1b[32m[ PASS    ]\x1b[0m name"); got != "[ PASS    ] name" {
		t.Errorf("got %q", got)
	}
}

func pad(hexTail string) string {
	return repeat("0", 64-len(hexTail)) + hexTail
}

func repeat(s string, n int) string {
	out := ""
	for i := 0; i < n; i++ {
		out += s
	}
	return out
}

// The Move test runner prints a reported value as a hex-encoded byte string of
// the form "<probe>=<value>". Attribution is by that label, never by position:
// the runner interleaves output across tests, so a value can appear after the
// result line of the test that produced it.
func TestMoveReportedValues(t *testing.T) {
	// "modulo_in_range=1" and "widening_cast=200", as printed.
	out := `Running Move unit tests
[debug] 0x6d6f64756c6f5f696e5f72616e67653d31
[ PASS    ] 0xcafe::modular_test::modulo_in_range
[debug] 0x776964656e696e675f636173743d323030
[ PASS    ] 0xcafe::casts_test::widening_cast
`
	got := moveReportedValues(out)
	if got["modulo_in_range"] != "1" {
		t.Errorf("modulo_in_range = %q, want \"1\"", got["modulo_in_range"])
	}
	if got["widening_cast"] != "200" {
		t.Errorf("widening_cast = %q, want \"200\"", got["widening_cast"])
	}
}

func TestMoveReportedValuesIgnoresUndecodableLines(t *testing.T) {
	// A bare value with no label cannot be attributed to a probe, so it is
	// skipped rather than guessed at.
	out := "[debug] 0x3432\n[debug] not-hex\n[debug] 0xzz\n"
	if got := moveReportedValues(out); len(got) != 0 {
		t.Errorf("expected nothing attributable, got %v", got)
	}
}

func TestMoveReportedValuesSurvivesInterleaving(t *testing.T) {
	// The value printed after the wrong result line still lands on its own
	// probe. Positional attribution would credit it to the other one.
	out := `[ PASS    ] 0xcafe::m::first
[debug] 0x66697273743d31
[ PASS    ] 0xcafe::m::second
`
	got := moveReportedValues(out)
	if got["first"] != "1" {
		t.Errorf("interleaved value lost: %v", got)
	}
	if _, wrong := got["second"]; wrong {
		t.Error("value attributed to the wrong probe")
	}
}
