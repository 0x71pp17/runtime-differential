#[test_only]
/// Assertion-free probes. Each test performs one operation and nothing else, so
/// running it is an observation rather than a verdict against an expectation:
/// if the test passes, the operation completed; if it fails, the operation
/// halted.
///
/// Nothing here encodes what MoveVM is believed to do.
module probes::arithmetic_test {
    use probes::arithmetic::opaque;
    use probes::report;

    #[test]
    fun add_overflow() {
        let m = opaque<u64>(18446744073709551615);
        let _ = m + 1;
    }

    #[test]
    fun subtraction_below_zero() {
        let z = opaque<u64>(0);
        let _ = z - 1;
    }

    #[test]
    fun division_by_zero() {
        let z = opaque<u64>(0);
        let _ = 1 / z;
    }

    #[test]
    fun shift_discards_high_bits() {
        let high = opaque<u8>(0x80);
        // Probes that complete report what they produced, so a reading records
        // the value and not merely that execution finished.
        report::emit(b"shift_discards_high_bits", ((high << 1) as u64));
    }

    #[test]
    fun shift_amount_exceeds_width() {
        let one = opaque<u8>(1);
        let n = opaque<u8>(8);
        report::emit(b"shift_amount_exceeds_width", ((one << n) as u64));
    }
}
