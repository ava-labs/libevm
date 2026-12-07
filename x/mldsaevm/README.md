# `mldsaevm`

ML-DSA ([FIPS 204](https://csrc.nist.gov/pubs/fips/204/final)) signature verification for the EVM, consisting of:

1. [`Precompile`](./precompile.go): a stateless precompile that verifies a signature; and
2. [`erc1271`](./erc1271): an [ERC-1271](https://eips.ethereum.org/EIPS/eip-1271) contract, written in [SpecOps](https://github.com/arr4n/specops), that stores exactly one public key in its own code and verifies signatures against it with the precompile.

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

Output is a 32-byte word equal to `1` if the signature is valid, otherwise empty. Malformed input is treated as an invalid signature and the precompile never reverts. Signalling failure with empty output means that calling an address without the precompile (e.g. on a chain where it isn't active) fails closed, because a call to an address without code also succeeds with empty output.

> [!NOTE]
> Gas pricing and the precompile address are yet to be determined.

## ERC-1271 contract

The runtime code for each variant ends with `v`, so deployment data is simply `initCode || pk`, where `pk` is `mldsa.PublicKey.Bytes()`. The constructor reverts unless the appended argument is exactly `p` bytes, and then deploys `runtime || pk`, which therefore ends with `v || pk`.

`isValidSignature(bytes32 hash, bytes signature)` expects `signature` to be `sig || c || context`. The runtime code:

1. `CODECOPY`s `v || pk` from the end of its own code into memory;
2. `CALLDATACOPY`s `sig || c || context` immediately after it;
3. `MSTORE`s `hash` as the message;
4. `STATICCALL`s the precompile; and
5. Returns the magic value `0x1626ba7e` if and only if the precompile returned a 32-byte `1`, otherwise a zero word.

The init code is generated per variant in Go, so the runtime code contains no branching on the variant and all sizes and offsets are compile-time constants.

> [!IMPORTANT]
> The runtime code requires `signature` to be *exactly* `s + 1 + c` bytes long. Because the precompile treats all bytes after the context as the message, any trailing bytes would otherwise act as a prefix to `hash`. Anyone holding *any* signature by the same key and with the same context (e.g. one produced for an unrelated protocol) over a message `prefix || h` could then pass it off as a signature over `h`. See `TestERC1271TrailingBytes`.

### Benefits

#### No public key in calldata

ML-DSA public keys are large (1312–2592 bytes). Providing one with every verification would add up to ~21k–41k gas of calldata (at 16 gas per non-zero byte), before any memory-expansion costs. Storing the key in contract storage instead would cost tens of cold `SLOAD`s per verification, and storing it as the code of a separate account requires an additional `EXTCODECOPY` of another (cold) account.

Instead, the key lives in the code that is already executing: `CODECOPY` costs 3 gas per word with no access surcharge, and the calldata carries only the signature, context, and hash.

#### One address, one public key

The deployed code is immutable: it has no storage, no `DELEGATECALL`, no `SELFDESTRUCT`, and no upgrade path. The public key is therefore fixed for the lifetime of the address, and the address *is* a commitment to the key.

This matters to anything that identifies a signer by its address. For example, [a Safe checks a contract signature](https://docs.safe.global/advanced/smart-account-signatures#contract-signature-eip-1271) by calling `isValidSignature()` on the owner address specified in the signature. If the verifying contract instead accepted the public key as part of the signature, then *any* key could be supplied and the Safe would additionally need, say, a [Guard](https://docs.safe.global/advanced/smart-account-guards) to check that the key belongs to an authorised owner. With the key in the contract's code, adding the contract's address as an owner authorises exactly one key, and no further check is required.

Deploying with `CREATE2` additionally allows the address to be computed off-chain from the deployer, salt, and deployment data (i.e. the public key and precompile address).

> [!NOTE]
> Safe v1.5.0 calls `isValidSignature(bytes32,bytes)`, which this contract implements. Safe v1.3.0 and v1.4.1 instead call the legacy `isValidSignature(bytes,bytes)`, which is not (yet) supported.

## Usage

```go
import (
	"crypto/mldsa"

	"github.com/ava-labs/libevm/x/mldsaevm"
	"github.com/ava-labs/libevm/x/mldsaevm/erc1271"
)

// Deployment
data, err := erc1271.DeploymentData(sk.PublicKey(), precompileAddress)

// Signing; the message MUST be the hash passed to isValidSignature()
sig, err := sk.Sign(nil, hash[:], &mldsa.Options{Context: context})
signature, err := erc1271.Signature(mldsaevm.MLDSA65, sig, context)
```

## Testing

Tests deploy the compiled contracts to a go-ethereum EVM with the precompile injected into `vm.PrecompiledContractsCancun`. The module is independent of libevm itself, which would otherwise conflict with go-ethereum, imported by SpecOps.
