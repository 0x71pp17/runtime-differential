// SPDX-License-Identifier: MIT
pragma solidity ^0.8.20;

/// Assertion-free bounds probes. Each reads one position or property of a
/// collection and emits what it produced.
contract BoundsTest {
    event Produced(uint256 value);

    function three() internal pure returns (uint256[] memory xs) {
        xs = new uint256[](3);
        xs[0] = 5;
        xs[1] = 6;
        xs[2] = 7;
    }

    function test_index_past_end() public {
        uint256[] memory xs = three();
        emit Produced(xs[3]);
    }

    /// Control: an index that is within the collection.
    function test_index_in_range() public {
        uint256[] memory xs = three();
        emit Produced(xs[2]);
    }

    function test_index_empty() public {
        uint256[] memory xs = new uint256[](0);
        emit Produced(xs[0]);
    }

    function test_length_of_empty() public {
        uint256[] memory xs = new uint256[](0);
        emit Produced(xs.length);
    }
}
