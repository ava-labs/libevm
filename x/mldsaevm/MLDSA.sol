// SPDX-License-Identifier: LGPL-3.0-or-later
pragma solidity ^0.8.4;

/// @notice Builds input for the ML-DSA precompile; see the mldsaevm README.
library MLDSA {
    /// @notice The public key's length is that of no ML-DSA parameter set.
    error UnsupportedPublicKeyLength(uint256 length);
    /// @notice The context is longer than the 255 bytes allowed by FIPS 204.
    error ContextTooLong(uint256 length);

    /// @notice Returns input for the precompile to verify `sig` as a signature
    /// over `message`, with `context`, by `pk`.
    /// @dev The public key and context are expected to be under the caller's
    /// control so invalid values revert. The signature isn't checked, as the
    /// precompile rejects one of the wrong length, which is therefore treated
    /// as any other invalid signature.
    function input(bytes memory pk, string memory context, bytes memory sig, bytes memory message)
        internal
        pure
        returns (bytes memory)
    {
        uint8 v;
        if (pk.length == 1312) {
            v = 44;
        } else if (pk.length == 1952) {
            v = 65;
        } else if (pk.length == 2592) {
            v = 87;
        } else {
            revert UnsupportedPublicKeyLength(pk.length);
        }
        uint256 c = bytes(context).length;
        if (c > 255) {
            revert ContextTooLong(c);
        }
        return abi.encodePacked(v, pk, c, context, sig.length, sig, message);
    }
}
