// SPDX-License-Identifier: LGPL-3.0-or-later
pragma solidity 0.8.39;

import "../MLDSA.sol";

// MLDSAInput exposes MLDSA.input() for testing.
contract MLDSAInput {
    function input(bytes memory pk, string memory context, bytes memory sig, bytes memory message)
        external
        pure
        returns (bytes memory)
    {
        return MLDSA.input(pk, context, sig, message);
    }
}
