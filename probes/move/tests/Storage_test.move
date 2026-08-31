#[test_only]
/// Assertion-free storage probes. Each test performs one storage operation and
/// prints what it read, so running it is an observation rather than a verdict.
module probes::storage_test {
    use probes::storage;
    use probes::report;

    const WHO: address = @0xBEEF;

    #[test]
    fun read_absent() {
        report::emit(b"read_absent", storage::read(WHO));
    }

    #[test(owner = @0xBEEF)]
    fun read_after_delete(owner: &signer) {
        storage::put(owner, 7);
        let _ = storage::take(WHO);
        report::emit(b"read_after_delete", storage::read(WHO));
    }

    #[test(owner = @0xBEEF)]
    fun write_when_present(owner: &signer) {
        storage::put(owner, 1);
        storage::put(owner, 2);
        report::emit(b"write_when_present", storage::read(WHO));
    }
}
