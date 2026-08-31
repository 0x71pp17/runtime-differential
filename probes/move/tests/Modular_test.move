#[test_only]
/// Assertion-free remainder and division probes.
module probes::modular_test {
    use probes::arithmetic::opaque;
    use probes::report;

    #[test]
    fun modulo_by_zero() {
        let b = opaque<u64>(0);
        report::emit(b"modulo_by_zero", 7 % b);
    }

    #[test]
    fun modulo_in_range() {
        let b = opaque<u64>(3);
        report::emit(b"modulo_in_range", 7 % b);
    }

    // Integer division discards the remainder rather than rounding.
    #[test]
    fun division_truncates() {
        let b = opaque<u64>(2);
        report::emit(b"division_truncates", 7 / b);
    }

    // Division where the result rounds to nothing at all.
    #[test]
    fun division_rounds_to_zero() {
        let b = opaque<u64>(2);
        report::emit(b"division_rounds_to_zero", 1 / b);
    }

    // Multiply then divide, in the order that overflows first.
    #[test]
    fun multiply_then_divide_overflow() {
        let a = opaque<u64>(18446744073709551615);
        report::emit(b"multiply_then_divide_overflow", (a * 2) / 2);
    }
}
