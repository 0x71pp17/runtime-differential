/// Storage helpers for the probes. Kept out of the test module so the probes
/// exercise ordinary global storage operations rather than anything test-only.
module probes::storage {
    struct Holder has key { v: u64 }

    public fun put(owner: &signer, v: u64) {
        move_to(owner, Holder { v })
    }

    public fun read(addr: address): u64 acquires Holder {
        borrow_global<Holder>(addr).v
    }

    public fun take(addr: address): u64 acquires Holder {
        let Holder { v } = move_from<Holder>(addr);
        v
    }
}
