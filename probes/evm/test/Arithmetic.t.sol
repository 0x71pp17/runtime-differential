// SPDX-License-Identifier: MIT
pragma solidity ^0.8.20;

/// Assertion-free probes. Each test performs one operation and nothing else, so
/// the result of running it is an observation rather than a verdict against an
/// expectation: if the call completes, the operation completed; if it reverts,
/// the test fails and the operation halted.
///
/// Nothing here encodes what the EVM is believed to do. Changing that belief
/// requires changing nothing in this file.
contract ArithmeticTest {
    /// Probes that complete emit what they produced, so a reading records the
    /// value and not merely that execution finished. Probes that halt emit
    /// nothing, because there was no value.
    event Produced(uint256 value);

    function test_add_overflow() public pure {
        uint64 x = type(uint64).max;
        x = x + 1;
    }

    function test_subtraction_below_zero() public pure {
        uint64 x = 0;
        x = x - 1;
    }

    function test_division_by_zero() public pure {
        uint64 a = 1;
        uint64 b = 0;
        a = a / b;
    }

    function test_shift_discards_high_bits() public {
        uint8 x = 0x80;
        x = x << 1;
        emit Produced(uint256(x));
    }

    function test_shift_amount_exceeds_width() public {
        uint8 x = 1;
        uint8 n = 8;
        x = x << n;
        emit Produced(uint256(x));
    }
}
