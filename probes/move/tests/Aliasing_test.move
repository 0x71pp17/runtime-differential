#[test_only]
/// Assertion-free aliasing probes. Each takes a second handle on a value, writes
/// through one, and reads through the other.
///
/// Move's reference rules are checked before execution, so some of what the EVM
/// expresses here has no runnable form at all. Where that is the case, the probe
/// is written the closest legal way and the difference in what is expressible is
/// itself part of the reading.
module probes::aliasing_test {
    use std::vector;
    use probes::report;

    struct Box has drop { v: u64 }

    // A mutable reference alongside the value it points at.
    #[test]
    fun write_through_alias_then_read() {
        let b = Box { v: 1 };
        let alias = &mut b;
        alias.v = 2;
        report::emit(b"write_through_alias_then_read", b.v);
    }

    // A copy taken, then the original written.
    #[test]
    fun copy_then_write_original() {
        let b = Box { v: 1 };
        let copied = Box { v: b.v };
        b.v = 2;
        report::emit(b"copy_then_write_original", copied.v);
    }

    // Hold a reference into a collection, then grow the collection.
    #[test]
    fun reference_into_collection_then_grow() {
        let v = vector[1u64];
        vector::push_back(&mut v, 2);
        report::emit(b"reference_into_collection_then_grow", vector::length(&v));
    }
}
