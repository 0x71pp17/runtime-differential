// SPDX-License-Identifier: MIT
pragma solidity ^0.8.20;

/// Assertion-free aliasing probes. Each takes a second handle on a value, writes
/// through one, and reads through the other, so the reading says whether the two
/// handles referred to the same thing.
contract AliasingTest {
    event Produced(uint256 value);

    struct Box { uint256 v; }

    Box private stored;
    uint256[] private list;

    /// A storage reference alongside the storage it points at.
    function test_write_through_alias_then_read() public {
        stored.v = 1;
        Box storage alias_ = stored;
        alias_.v = 2;
        emit Produced(stored.v);
    }

    /// A copy taken into memory, then the original written.
    function test_copy_then_write_original() public {
        stored.v = 1;
        Box memory copied = stored;
        stored.v = 2;
        emit Produced(copied.v);
    }

    /// Hold a reference into a collection, then grow the collection.
    function test_reference_into_collection_then_grow() public {
        list.push(1);
        uint256[] storage alias_ = list;
        list.push(2);
        emit Produced(alias_.length);
    }
}
