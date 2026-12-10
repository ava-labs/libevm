// SPDX-License-Identifier: LGPL-3.0-or-later
pragma solidity 0.5.17;

import "./ERC1271.sol";

// QeyReference is the Solidity equivalent of a Qey, used as a differential-
// testing oracle so it MUST remain obviously correct.
contract QeyReference is ERC1271 {
    bytes private prefix; // v || pk || c || context
    uint256 private sigLength;
    address private precompile;

    constructor(bytes memory pk, bytes memory context, address _precompile) public {
        uint8 v;
        if (pk.length == 1312) {
            v = 44;
            sigLength = 2420;
        } else if (pk.length == 1952) {
            v = 65;
            sigLength = 3309;
        } else if (pk.length == 2592) {
            v = 87;
            sigLength = 4627;
        } else {
            revert();
        }
        require(context.length <= 255);

        prefix = abi.encodePacked(v, pk, uint8(context.length), context);
        precompile = _precompile;
    }

    function isValidSignature(bytes32 _hash, bytes memory _signature) public view returns (bytes4) {
        if (_signature.length != sigLength) {
            return bytes4(0);
        }
        (bool success, bytes memory result) = precompile.staticcall(abi.encodePacked(prefix, _signature, _hash));
        if (success && result.length == 32 && abi.decode(result, (uint256)) == 1) {
            return MAGICVALUE;
        }
        return bytes4(0);
    }
}
