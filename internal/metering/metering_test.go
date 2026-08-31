package metering

import "testing"

// Fixtures are verbatim excerpts of what the toolchains actually printed. The
// two runtimes format durations differently and neither format is Go's default,
// so both need reading rather than assuming.

func TestParseRustDuration(t *testing.T) {
	// The shapes forge emits. Composite values are a sum, not a maximum.
	cases := []struct {
		in   string
		want int64
	}{
		{"805µs 666ns", 805666},
		{"1ms", 1_000_000},
		{"2s", 2_000_000_000},
		{"1ms 500µs", 1_500_000},
		{"0.5ms", 500_000},
		{"", 0},
		{"not a duration", 0},
	}
	for _, c := range cases {
		if got := parseRustDuration(c.in); got != c.want {
			t.Errorf("parseRustDuration(%q) = %d, want %d", c.in, got, c.want)
		}
	}
}

func TestParseGoDuration(t *testing.T) {
	if got := parseGoDuration("171.749663ms"); got != 171749663 {
		t.Errorf("got %d ns, want 171749663", got)
	}
	if got := parseGoDuration("garbage"); got != 0 {
		t.Errorf("unparseable duration should read 0, got %d", got)
	}
}

func TestParseGoDurationFromBenchmark(t *testing.T) {
	// The line the aptos benchmark prints, verbatim.
	if got := parseGoDuration("171.749663ms"); got != 171749663 {
		t.Errorf("got %d ns, want 171749663", got)
	}
}

func TestWarmTimeRegexPrefersWarm(t *testing.T) {
	// The benchmark reports both; the cold figure also measures loading the
	// module, so the warm one is the one taken.
	out := "Running time (cold code cache): 183.751785ms\nRunning time (warm code cache): 171.749663ms\n"
	m := warmTime.FindStringSubmatch(out)
	if m == nil {
		t.Fatal("warm running time not found in benchmark output")
	}
	if got := parseGoDuration(m[1]); got != 171749663 {
		t.Errorf("took the wrong figure: %d ns", got)
	}
}

func TestGasUsedRegex(t *testing.T) {
	out := `{"Result": {"gas_used": 9148, "success": true}}`
	m := gasUsed.FindStringSubmatch(out)
	if m == nil || m[1] != "9148" {
		t.Errorf("gas_used not read from %q", out)
	}
}
