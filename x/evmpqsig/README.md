# `evmpqsig`

Post-quantum signature verification for EVM accounts, using ML-DSA ([FIPS 204](https://csrc.nist.gov/pubs/fips/204/final)).

The package has two parts:

1. [`MLDSAPrecompile`](./precompile.go): a stateless precompile that verifies an ML-DSA signature; and
2. [`quill`](./quill): the Quill Verifier, an [ERC-1271](https://eips.ethereum.org/EIPS/eip-1271) contract that verifies signatures by a single ML-DSA public key.

Each Quill Verifier holds exactly one public key, and one context string, in its own code. Anything that accepts ERC-1271 signatures, such as a Safe, can then use the Quill Verifier's address as a post-quantum signer: `isValidSignature(hash, signature)` verifies `signature` against the embedded public key and context using the precompile.

## Benefits

### No public key in transactions

ML-DSA public keys are large: 1312, 1952, or 2592 bytes, each more than half the size of the respective signature. Because the public key lives in the Quill Verifier's code, transactions carry only the signature, which keeps them, and therefore blocks, smaller. It also avoids paying for the public key as calldata (~21k–41k gas per verification) or reading it from storage.

### One address, one public key

The deployed code is immutable, so the public key is fixed for the lifetime of the address. If the Quill Verifier is deployed with `CREATE2` then the address is also a commitment to the public key, because it is derived from the hash of the init code, which includes the public key.

This matters to anything that identifies a signer by its address. For example, [a Safe checks a contract signature](https://docs.safe.global/advanced/smart-account-signatures#contract-signature-eip-1271) by calling `isValidSignature()` on the owner address specified in the signature. If a Quill Verifier instead accepted the public key as part of the signature, then *any* public key could be supplied and the Safe would additionally need, say, a [Guard](https://docs.safe.global/advanced/smart-account-guards) to check that the public key belongs to an authorised owner. With the public key in the Quill Verifier's code, adding the Quill Verifier's address as an owner authorises exactly one public key. Quill Verifiers are therefore both easy to use, because they compose with anything that accepts standard ERC-1271 signatures, and hard to misuse, because there is no additional configuration to get wrong.

A `CREATE2` commitment has a further benefit: anyone can validate a deployment off-chain, with only the public key, the context, and the address. Given constant data, such as the deployer, the salt, the precompile address, and the version of `quill.InitCode()`, recomputing the address confirms that it commits to the public key and context, without access to chain state. This is useful for security audits.

### Fixed context

The ML-DSA context string is stored in the Quill Verifier's code alongside the public key, so it is covered by the same commitment. A signature by the same key for another purpose, under a different context, is therefore rejected even if the signed message is 32 bytes. If the context were instead part of the signature, any such signature could be repackaged for a Quill Verifier. Any context of at most 255 bytes is accepted, including an empty one, but a non-empty context that is unique to Quill Verifiers is RECOMMENDED.

Thank you to [@Polypup](https://github.com/Polypup) for this recommendation.

### Chain binding

A Quill Verifier verifies whatever 32-byte hash it is given, and has no knowledge of the chain it is deployed on. Because the address is derived with `CREATE2`, the same public key, context, deployer, and salt result in the same Quill Verifier address on every chain. Protection against replay across chains is therefore the responsibility of the caller, which is expected to bind the hash to the chain, as Safe does by including the chain ID in its EIP-712 domain separator.

## Precompile

Input is a plain concatenation of fixed- and length-prefixed fields; there is no ABI encoding.

| Field | Length (bytes) | Notes |
|---|---|---|
| `v` | 1 | `44`, `65`, or `87` to select ML-DSA-44, -65, or -87 |
| `pk` | `p` | Public key: 1312, 1952, or 2592 |
| `c` | 32 | Length of the context string; FIPS 204 limits it to 255 |
| `context` | `c` | Context string |
| `s` | 32 | Length of the signature, which MUST be 2420, 3309, or 4627, respectively |
| `sig` | `s` | Signature |
| `msg` | remainder | The signed message |

Lengths are big-endian 32-byte words, which is how both the ABI and Solidity's in-memory `bytes` encode them. A context length can't be silently truncated, as it could if it had to be cast to a single byte. The explicit signature length makes the boundary between signature and message unambiguous: a signature of any other length is rejected, so bytes can't be moved across the boundary to have a signature accepted for a message other than the one signed.

A field has a length if it is controlled by an attacker, or if its length varies. The public key and context are controlled by the account owner, but only the context varies in length: the public key's length is determined by `v`, so it has none. The signature's length is also determined by `v`, but the signature is controlled by an attacker, so it has one. This moves the length check that every user of the precompile needs, such as the [Quill Verifier's](#quill-verifiers), into the precompile itself.

[`MLDSA.sol`](./MLDSA.sol) is a Solidity library that builds input from a public key, context, signature, and message, inferring `v` from the length of the public key:

```solidity
import "./MLDSA.sol";

(bool ok, bytes memory out) = precompile.staticcall(MLDSA.input(pk, context, sig, message));
bool valid = ok && out.length == 32 && abi.decode(out, (uint256)) == 1;
```

It reverts if the public key or context, which are expected to be under the caller's control, is invalid. A signature of the wrong length isn't checked, as the precompile rejects it like any other invalid signature.

> [!IMPORTANT]
> Callers MUST check that the public key's length is that of the parameter set selected by `v`, and SHOULD use `MLDSA.input()`, which does so. The precompile can't detect a missing or short public key, e.g. from an uninitialised value, because the bytes that follow it, including the attacker-controlled signature, would complete it.

Output is a 32-byte word equal to `1` if the signature is valid, otherwise empty. Verification is that of FIPS 204 except that every signature is rejected for a public key whose `t1` component is zero (see [below](#zero-public-keys)). Malformed input is treated as an invalid signature and the precompile never reverts. Empty output on failure means that calling an address without the precompile fails closed.

> [!NOTE]
> Gas pricing is preliminary and the precompile address is yet to be determined.

## Quill Verifiers

A Quill Verifier is written in [SpecOps](https://github.com/arr4n/specops), compiled by `quill.InitCode()`, and tested against a production EVM implementation.

`isValidSignature(bytes32 hash, bytes signature)` returns the ERC-1271 magic value if `signature` is a valid signature over `hash` by the embedded public key, otherwise zero. `signature` MUST be exactly the ML-DSA signature, made with the Quill Verifier's context; any other length is rejected. The Quill Verifier passes the ABI length of `signature` to the precompile, which performs the check, so trailing bytes can't become a prefix of the hash. All other calls revert, as do any call or deployment with non-zero value. `quill.InitCode()` returns an error for a public key whose `t1` component is zero (see [below](#zero-public-keys)).

### Zero public keys

The goal of this package is to be easy to use and hard to misuse, without guarding against every possible mistake. Users are responsible for taking reasonable steps to use it correctly, e.g. generating keys with the `mldsa` package, which never produces a key that allows keyless forgery, except with negligible probability. Such keys exist, e.g. one whose `t1` coefficients are all zero or all at their maximum, but have to be deliberately constructed, so they aren't detected.

The single exception is a public key whose `t1` component is zero, i.e. every byte after the 32-byte seed, rho, is zero, for which FIPS 204 accepts a signature that anyone can compute without the private key. This is the key that results from a failure to initialise one, e.g. in storage or in a Quill Verifier's code, and that a bug can therefore deliver to the precompile. `evmpqsig.ZeroMLDSAPublicKey()` detects it with a trivial check, so:

1. The precompile rejects every signature for it, so such a bug fails closed. This is the only deviation from FIPS 204 verification.
2. `quill.InitCode()` returns an error for it, as no signature would ever be valid.
3. The init code doesn't check, so a Quill Verifier with such a key can be deployed by other means. It can't be forged, as the precompile rejects every signature, so it can only ever return zero and is no worse than any other address that never returns the magic value. An on-chain check would add a loop over up to 2560 bytes of public key to the constructor.

> [!NOTE]
> Safe v1.5.0 calls `isValidSignature(bytes32,bytes)`, which a Quill Verifier implements. Safe v1.3.0 and v1.4.1 instead call the legacy `isValidSignature(bytes,bytes)`, which is not (yet) supported.

## Usage

```go
import (
	"crypto/mldsa"

	"github.com/ava-labs/libevm/common"
	"github.com/ava-labs/libevm/core/types"
	"github.com/ava-labs/libevm/crypto"
	"github.com/ava-labs/libevm/x/evmpqsig"
	"github.com/ava-labs/libevm/x/evmpqsig/quill"
)

// Deployment with CREATE2, via the deterministic deployment proxy.
// A direct deployment with {To: nil, Data: initCode} works but is NOT
// RECOMMENDED, as the resulting CREATE address doesn't commit to the public key.
deployer := common.HexToAddress("0x4e59b44847b379578588920cA78FbF26c0B4956C")
initCode, err := quill.InitCode[evmpqsig.MLDSA](sk.PublicKey(), context, precompileAddress)
tx := types.NewTx(&types.DynamicFeeTx{
	To:   &deployer,
	Data: append(salt[:], initCode...),
	// ...
})

// Address, computable without deploying
initCodeHash, err := quill.InitCodeHash[evmpqsig.MLDSA](sk.PublicKey(), context, precompileAddress)
verifier := crypto.CreateAddress2(deployer, salt, initCodeHash[:])

// Signing; the message MUST be the hash passed to isValidSignature() and the
// context MUST be the one passed to InitCode()
signature, err := sk.Sign(nil, hash[:], &mldsa.Options{Context: context})
```

## Appendix: external μ

ML-DSA signs μ = SHAKE256(`tr` ‖ `0x00` ‖ `c` ‖ `context` ‖ `msg`), a 64-byte digest where `tr` = SHAKE256(`pk`).
Go's `crypto.MLDSAMu` lets a signer, such as an HSM, receive μ instead of the message, but the resulting signature is an ordinary one that the precompile already verifies given `msg` and `context`.

The precompile therefore doesn't accept μ in place of `msg`:

1. A contract verifying μ would almost certainly need to know `msg` anyway, and since `pk` is already required, only `context` has to be added.
2. Accepting μ would save at most 255 bytes of `context`, at the expense of computing μ that regular verification computes natively.
3. An allowlist, if required, can be kept over Keccak256 of `msg` and `context` so each entry fits in a single storage word.

Support is only necessary for a contract that receives a trusted μ without the message.
If that's ever needed and the Go standard library exposes verification against μ, it can be added as a backwards-compatible upgrade by setting the high bit of `v`, which no current variant uses.
