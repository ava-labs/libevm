// SPDX-License-Identifier: LGPL-3.0
pragma solidity 0.8.39;

interface IMLDSA {
    function StorePublicKey(bytes calldata pub) external returns (address);

    function MLDSA44(bytes calldata pub, bytes calldata sig, bytes calldata msg, string calldata context) external pure returns(bytes32);
    function MLDSA44(address pub, bytes calldata sig, bytes calldata msg, string calldata context) external returns(bytes32);
    function MLDSA65(bytes calldata pub, bytes calldata sig, bytes calldata msg, string calldata context) external pure returns(bytes32);
    function MLDSA65(address pub, bytes calldata sig, bytes calldata msg, string calldata context) external returns(bytes32);
    function MLDSA87(bytes calldata pub, bytes calldata sig, bytes calldata msg, string calldata context) external pure returns(bytes32);
    function MLDSA87(address pub, bytes calldata sig, bytes calldata msg, string calldata context) external returns(bytes32);

    /**
     * @notice Implements ERC1271 signature validation.
     * @dev Callers MUST verify that the public key associated with `input` is an allowed signer.
     * @param hash  Digest of signed data.
     * @param input Concatenation of:
     *  (1) Selector of one of the above MLDSA*() functions;
     *  (2) Public-key bytes or address as required by respective function;
     *  (3) Signature bytes of `hash`, not of its preimage; and
     *  (4) Context string.
     */
    function isValidSignature(bytes32 hash, bytes calldata input) external view returns (bytes4 magicValue);
}
