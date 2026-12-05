// SPDX-License-Identifier: LGPL-3.0
pragma solidity 0.8.39;

interface IMLDSA {
    function StorePublicKey(bytes calldata pub) external returns (address);

    function MLDSA44(bytes calldata pub, bytes calldata sig, bytes calldata msg, string calldata context) external pure;
    function MLDSA44(address pub, bytes calldata sig, bytes calldata msg, string calldata context) external;
    function MLDSA65(bytes calldata pub, bytes calldata sig, bytes calldata msg, string calldata context) external pure;
    function MLDSA65(address pub, bytes calldata sig, bytes calldata msg, string calldata context) external;
    function MLDSA87(bytes calldata pub, bytes calldata sig, bytes calldata msg, string calldata context) external pure;
    function MLDSA87(address pub, bytes calldata sig, bytes calldata msg, string calldata context) external;
}
