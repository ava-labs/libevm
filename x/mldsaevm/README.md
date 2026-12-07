# `mldsaevm`

Post-quantum signature verification for EVM accounts, using ML-DSA ([FIPS 204](https://csrc.nist.gov/pubs/fips/204/final)).

The package has two parts:

1. [`Precompile`](./precompile.go): a stateless precompile that verifies an ML-DSA signature; and
2. [`erc1271`](./erc1271): an [ERC-1271](https://eips.ethereum.org/EIPS/eip-1271) contract that acts as a signer for a single ML-DSA public key.

Each deployment of the ERC-1271 contract holds exactly one public key in its own code. Anything that accepts ERC-1271 signatures, such as a Safe, can then use the contract's address as a post-quantum signer: `isValidSignature(hash, signature)` verifies `signature` against the embedded key using the precompile.

## Benefits

### No public key in transactions

ML-DSA public keys are large: 1312, 1952, or 2592 bytes, each more than half the size of the respective signature. Because the key lives in the contract's code, transactions carry only the signature, which keeps them, and therefore blocks, smaller. It also avoids paying for the key as calldata (~21k–41k gas per verification) or reading it from storage.

### One address, one public key

The deployed code is immutable, so the public key is fixed for the lifetime of the address and the address is a commitment to the key.

This matters to anything that identifies a signer by its address. For example, [a Safe checks a contract signature](https://docs.safe.global/advanced/smart-account-signatures#contract-signature-eip-1271) by calling `isValidSignature()` on the owner address specified in the signature. If the verifying contract instead accepted the public key as part of the signature, then *any* key could be supplied and the Safe would additionally need, say, a [Guard](https://docs.safe.global/advanced/smart-account-guards) to check that the key belongs to an authorised owner. With the key in the contract's code, adding the contract's address as an owner authorises exactly one key.

## Precompile

Input is a plain concatenation of fixed- and length-prefixed fields; there is no ABI encoding.

| Field | Length (bytes) | Notes |
|---|---|---|
| `v` | 1 | `44`, `65`, or `87` to select ML-DSA-44, -65, or -87 |
| `pk` | `p` | Public key: 1312, 1952, or 2592 |
| `sig` | `s` | Signature: 2420, 3309, or 4627 |
| `c` | 1 | Length of the context string; FIPS 204 limits it to 255 |
| `context` | `c` | Context string |
| `msg` | remainder | The signed message |

Output is a 32-byte word equal to `1` if the signature is valid, otherwise empty. Malformed input is treated as an invalid signature and the precompile never reverts. Empty output on failure means that calling an address without the precompile fails closed.

> [!NOTE]
> Gas pricing and the precompile address are yet to be determined.

## ERC-1271 contract

The contract is written in [SpecOps](https://github.com/arr4n/specops) and compiled by `erc1271.InitCode()`.

`isValidSignature(bytes32 hash, bytes signature)` returns the ERC-1271 magic value if `signature` is a valid signature over `hash` by the embedded key, otherwise zero. `signature` MUST be exactly `sig || c || context`, as built by `erc1271.Signature()`; any other length is rejected.

> [!NOTE]
> Safe v1.5.0 calls `isValidSignature(bytes32,bytes)`, which this contract implements. Safe v1.3.0 and v1.4.1 instead call the legacy `isValidSignature(bytes,bytes)`, which is not (yet) supported.

## Usage

```go
import (
	"crypto/mldsa"

	"github.com/ava-labs/libevm/core/types"
	"github.com/ava-labs/libevm/x/mldsaevm/erc1271"
)

// Deployment
initCode, err := erc1271.InitCode(sk.PublicKey(), precompileAddress)
tx := types.NewTx(&types.DynamicFeeTx{
	To:   nil, // contract deployment
	Data: initCode,
	// ...
})

// Signing; the message MUST be the hash passed to isValidSignature()
sig, err := sk.Sign(nil, hash[:], &mldsa.Options{Context: context})
signature, err := erc1271.Signature(sk.PublicKey().Parameters(), sig, context)
```

## Testing

Tests deploy the compiled contracts to a go-ethereum EVM with the precompile injected into `vm.PrecompiledContractsCancun`. The module is independent of libevm itself, which would otherwise conflict with go-ethereum, imported by SpecOps.
