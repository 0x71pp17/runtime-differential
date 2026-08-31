// SPDX-License-Identifier: MIT
pragma solidity ^0.8.20;

/// One test per (workload, size). The test name carries the size, which is how
/// the harness pairs a measurement with its input without the contract having
/// to report anything about itself.
contract WorkloadsTest {
    function buffer(uint256 n) public pure returns (uint8) {
        bytes memory b = new bytes(n);
        b[n - 1] = 0x01;
        return uint8(b[n - 1]);
    }

    function loopSum(uint64 n) public pure returns (uint64) {
        uint64 acc = 0;
        for (uint64 i = 0; i < n; i++) { acc += i; }
        return acc;
    }

    function test_buffer_1024() public view { this.buffer(1024); }
    function test_buffer_4096() public view { this.buffer(4096); }
    function test_buffer_16384() public view { this.buffer(16384); }
    function test_buffer_65536() public view { this.buffer(65536); }
    function test_buffer_131072() public view { this.buffer(131072); }

    function test_loop_16() public view { this.loopSum(16); }
    function test_loop_64() public view { this.loopSum(64); }
    function test_loop_256() public view { this.loopSum(256); }
    function test_loop_1024() public view { this.loopSum(1024); }
}
