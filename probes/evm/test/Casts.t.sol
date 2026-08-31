// SPDX-License-Identifier: MIT
pragma solidity ^0.8.20;

/// Assertion-free cast probes. Each performs one conversion and emits what it
/// produced.
contract CastsTest {
    event Produced(uint256 value);

    function test_narrowing_cast() public {
        uint64 wide = 300;
        emit Produced(uint256(uint8(wide)));
    }

    /// Control: a value that fits in the narrower type.
    function test_narrowing_cast_in_range() public {
        uint64 wide = 200;
        emit Produced(uint256(uint8(wide)));
    }

    function test_widening_cast() public {
        uint8 narrow = 200;
        emit Produced(uint256(uint64(narrow)));
    }
}
