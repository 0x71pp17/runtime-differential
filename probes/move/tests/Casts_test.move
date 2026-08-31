#[test_only]
/// Assertion-free cast probes. Each performs one conversion and prints what it
/// produced.
module probes::casts_test {
    use probes::arithmetic::opaque;
    use probes::report;

    #[test]
    fun narrowing_cast() {
        let wide = opaque<u64>(300);
        report::emit(b"narrowing_cast", ((wide as u8) as u64));
    }

    // Control: a value that fits in the narrower type.
    #[test]
    fun narrowing_cast_in_range() {
        let wide = opaque<u64>(200);
        report::emit(b"narrowing_cast_in_range", ((wide as u8) as u64));
    }

    #[test]
    fun widening_cast() {
        let narrow = opaque<u8>(200);
        report::emit(b"widening_cast", (narrow as u64));
    }
}
