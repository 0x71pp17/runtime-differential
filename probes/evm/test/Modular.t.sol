// SPDX-License-Identifier: MIT
pragma solidity ^0.8.20;

/// Assertion-free remainder and division probes.
contract ModularTest {
    event Produced(uint256 value);

    function test_modulo_by_zero() public {
        uint64 a = 7;
        uint64 b = 0;
        emit Produced(uint256(a % b));
    }

    function test_modulo_in_range() public {
        uint64 a = 7;
        uint64 b = 3;
        emit Produced(uint256(a % b));
    }

    /// Integer division discards the remainder rather than rounding.
    function test_division_truncates() public {
        uint64 a = 7;
        uint64 b = 2;
        emit Produced(uint256(a / b));
    }

    /// Division where the result rounds to nothing at all.
    function test_division_rounds_to_zero() public {
        uint64 a = 1;
        uint64 b = 2;
        emit Produced(uint256(a / b));
    }

    /// Multiply then divide, in the order that overflows first.
    function test_multiply_then_divide_overflow() public {
        uint64 a = type(uint64).max;
        emit Produced(uint256((a * 2) / 2));
    }
}
