/// A probe reports what it produced as a single self-identifying line.
///
/// The obvious approach, printing the value alone and attaching it to the next
/// result line, is unsound: the test runner interleaves output across tests, so
/// a value can appear after the result line of the test that produced it and be
/// credited to the wrong probe. That produced readings that changed between runs
/// of the same unchanged code.
///
/// Encoding the probe name and the value into one printed value removes the
/// ordering dependence entirely: whatever order the lines arrive in, each line
/// says which probe it belongs to.
module probes::report {
    use std::debug;
    use std::vector;

    /// Decimal digits of a value, as bytes.
    fun digits(v: u64): vector<u8> {
        if (v == 0) { return vector[48u8] };
        let out = vector::empty<u8>();
        while (v > 0) {
            vector::push_back(&mut out, ((48 + v % 10) as u8));
            v = v / 10
        };
        vector::reverse(&mut out);
        out
    }

    /// Print `<probe>=<value>` as one line.
    public fun emit(probe: vector<u8>, value: u64) {
        let out = probe;
        vector::push_back(&mut out, 61u8);
        vector::append(&mut out, digits(value));
        debug::print(&out)
    }
}
