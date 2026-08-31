// SPDX-License-Identifier: MIT
pragma solidity ^0.8.20;

/// Assertion-free storage probes. Each test performs one storage operation and
/// emits what it read, so running it is an observation rather than a verdict.
///
/// The analogy being drawn: a mapping entry keyed by address here stands against
/// a resource held at an address on the Move side. It is the closest equivalent,
/// not an identity, and the readings are worth more than the analogy.
contract StorageTest {
    event Produced(uint256 value);

    mapping(address => uint256) private held;

    address private constant WHO = address(0xBEEF);

    function test_read_absent() public {
        emit Produced(held[WHO]);
    }

    function test_read_after_delete() public {
        held[WHO] = 7;
        delete held[WHO];
        emit Produced(held[WHO]);
    }

    function test_write_when_present() public {
        held[WHO] = 1;
        held[WHO] = 2;
        emit Produced(held[WHO]);
    }
}
