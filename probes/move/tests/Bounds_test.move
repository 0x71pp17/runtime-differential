#[test_only]
/// Assertion-free bounds probes. Each reads one position or property of a
/// collection and reports what it produced.
module probes::bounds_test {
    use probes::report;
    use std::vector;

    fun three(): vector<u64> {
        let xs = vector::empty<u64>();
        vector::push_back(&mut xs, 5);
        vector::push_back(&mut xs, 6);
        vector::push_back(&mut xs, 7);
        xs
    }

    #[test]
    fun index_past_end() {
        let xs = three();
        report::emit(b"index_past_end", *vector::borrow(&xs, 3));
    }

    /// Control: an index that is within the collection.
    #[test]
    fun index_in_range() {
        let xs = three();
        report::emit(b"index_in_range", *vector::borrow(&xs, 2));
    }

    #[test]
    fun index_empty() {
        let xs = vector::empty<u64>();
        report::emit(b"index_empty", *vector::borrow(&xs, 0));
    }

    #[test]
    fun length_of_empty() {
        let xs = vector::empty<u64>();
        report::emit(b"length_of_empty", vector::length(&xs));
    }
}
