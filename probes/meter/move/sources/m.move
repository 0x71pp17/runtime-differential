/// The Move side of each metered workload, as an entry function so it can be
/// simulated as a transaction. Gas is only reported for a transaction, which is
/// why these are not unit tests like the outcome probes.
module meter::m {
    use std::vector;

    /// Build a buffer of n bytes and read its length, so it cannot be elided.
    public entry fun buffer(n: u64) {
        let v = vector::empty<u8>();
        let i = 0;
        while (i < n) { vector::push_back(&mut v, 1); i = i + 1 };
        assert!(vector::length(&v) == n, 0);
    }

    /// Accumulate over n iterations and read the result, so it cannot be elided.
    public entry fun loop_sum(n: u64) {
        let i = 0;
        let acc = 0;
        while (i < n) { acc = acc + i; i = i + 1 };
        assert!(acc >= 0, 0);
    }
}
