// Copyright 2026 the libevm authors.
//
// The libevm additions to go-ethereum are free software: you can redistribute
// them and/or modify them under the terms of the GNU Lesser General Public License
// as published by the Free Software Foundation, either version 3 of the License,
// or (at your option) any later version.
//
// The libevm additions are distributed in the hope that they will be useful,
// but WITHOUT ANY WARRANTY; without even the implied warranty of
// MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the GNU Lesser
// General Public License for more details.
//
// You should have received a copy of the GNU Lesser General Public License
// along with the go-ethereum library. If not, see
// <http://www.gnu.org/licenses/>.

package qeys

import (
	"crypto/mldsa"
	"fmt"
	"slices"

	. "github.com/arr4n/specops"
	"github.com/arr4n/specops/stack"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"

	"github.com/ava-labs/libevm/x/mldsaevm/internal/paramset"
	"github.com/ava-labs/libevm/x/mldsaevm/internal/specopsmut"
)

// runtimeCode returns the runtime code, which ends with v || pk.
func runtimeCode(pk *mldsa.PublicKey, precompile common.Address) (Code, error) {
	params := pk.Parameters()
	keyType, ok := paramset.Selector(params)
	if !ok {
		return nil, fmt.Errorf("unsupported ML-DSA parameters %s", params)
	}

	//       calldata pos | contents      | bytes
	// ------------------ | ------------- | -----
	//                  0 | selector      | 4
	//
	// ABI-encoded data starts here so is all offset by selector length of 4
	//
	//                  4 | hash          | 32
	//          4+32 = 36 | payloadOffset | 32
	//
	// ABI encoding allows other bytes here but standard encoding doesn't
	//
	//    4+payloadOffset | payloadLen    | 32
	// 4+payloadOffset+32 | sig||c||ctx   | payloadLen
	const (
		wordBits              = 256
		wordBytes             = wordBits / 8
		selectorPos           = 0
		selectorBytes         = 4
		hashPos               = selectorPos + selectorBytes
		hashBytes             = wordBytes
		payloadOffsetPos      = hashPos + hashBytes
		payloadLenBytes       = wordBytes
		contextLenBytes       = 1
		precompileResultBytes = wordBytes
	)
	bits := func(bytes int) int { return 8 * bytes }

	const (
		stackPayloadPos = Inverted(DUP1) + iota
		stackPayloadLen
		stackSuccess
	)
	pushPayloadPosAndLen := Code{
		stack.ExpectDepth(0),
		Fn(ADD,
			PUSH(selectorBytes+payloadLenBytes),      // 4 + 32
			Fn(CALLDATALOAD, PUSH(payloadOffsetPos)), // payloadOffset
		), // payloadPos
		Fn(CALLDATALOAD,
			Fn(SUB, stackPayloadPos, PUSH(payloadLenBytes)),
		), // payloadLen
	}

	const (
		isValidSignatureSig = "isValidSignature(bytes32,bytes)"
		typedKeyPos         = Label("v || pk")
		sigCheckJumpDest    = JUMPDEST("isValidSignature")
		lengthOK            = JUMPDEST("payload length OK")
	)
	typedKeyLen := 1 + params.PublicKeySize() // v || pk

	const mloadCheckIsRedundant = "the precompile returns 32 bytes iff the signature is valid so the MLOAD check is defence in depth"

	return Code{
		Fn(JUMPI,
			PUSH(sigCheckJumpDest),
			Fn(AND,
				Fn(ISZERO, CALLVALUE),
				Fn(EQ,
					Fn(
						specopsmut.Tolerate(SHR, specopsmut.Tolerance{
							Match:  specopsmut.ReplacedBy(SAR),
							Reason: "the selector's most significant bit is 0 so it can't be matched by a sign-extended word",
						}),
						PUSH(wordBits-bits(selectorBytes)),
						Fn(CALLDATALOAD, PUSH0),
					),
					PUSHSelector(isValidSignatureSig),
				),
			),
		),
		// Every JUMPI is followed by [stack.ExpectDepth], mirrored by
		// [stack.SetDepth] after the respective JUMPDEST.
		stack.ExpectDepth(0),
		// else
		Fn(REVERT,
			specopsmut.Tolerate(PUSH0, specopsmut.Tolerance{
				Match:  specopsmut.ReplacedBy(specopsmut.Any()),
				Reason: "the offset of zero-length data is irrelevant",
			}),
			PUSH0,
		),

		JUMPDEST(sigCheckJumpDest), stack.SetDepth(0),
		pushPayloadPosAndLen,
		stack.ExpectDepth(2), // [payloadPos, payloadLen]

		// The precompile treats all bytes after the context as the message so
		// any trailing bytes would act as a prefix to the hash.
		Fn(JUMPI,
			PUSH(lengthOK),
			Fn(EQ,
				stackPayloadLen,
				Fn(ADD, // len(sig || c || ctx)
					PUSH(params.SignatureSize()+contextLenBytes), // len(sig || c)
					Fn(BYTE, // c = len(ctx)
						PUSH0,
						Fn(CALLDATALOAD,
							Fn(ADD, stackPayloadPos, PUSH(params.SignatureSize())),
						),
					),
				),
			),
		),
		stack.ExpectDepth(2), // [payloadPos, payloadLen]
		// else
		Fn(RETURN, // zero, i.e. not the magic value
			specopsmut.Tolerate(PUSH0, specopsmut.Tolerance{
				Match:  specopsmut.ReplacedBy(specopsmut.Any()),
				Reason: "memory is yet to be written so is all zero",
			}),
			PUSH(wordBytes),
		),

		JUMPDEST(lengthOK), stack.SetDepth(2), // [payloadPos, payloadLen]
		// Precompile input: v || pk || sig || c || context || hash
		specopsmut.ToleratePermute(
			"the typed key (v || pk), the payload, and the hash are written to disjoint memory",
			Fn(CODECOPY,
				PUSH0,
				PUSH(typedKeyPos),
				specopsmut.Tolerate(PUSH(typedKeyLen), specopsmut.Tolerance{
					Match:  specopsmut.ReplacedBy(PUSH(typedKeyLen + 1)),
					Reason: "the extra byte is overwritten by the payload",
				}),
			),
			Fn(CALLDATACOPY, PUSH(typedKeyLen), stackPayloadPos, stackPayloadLen),
			Fn(MSTORE,
				Fn(ADD, PUSH(typedKeyLen), stackPayloadLen),
				Fn(CALLDATALOAD, PUSH(hashPos)),
			),
		),
		Fn(STATICCALL,
			specopsmut.Tolerate(GAS, specopsmut.Tolerance{
				Match:  specopsmut.ReplacedBy(specopsmut.Any()),
				Reason: "the precompile is yet to be priced so any amount of gas suffices",
			}),
			PUSH(precompile),
			PUSH0, Fn(ADD, PUSH(typedKeyLen+hashBytes), stackPayloadLen), // (len(v || pk) + len(hash)) + len(sig || c || context)
			PUSH0,
			specopsmut.Tolerate(PUSH(precompileResultBytes), specopsmut.Tolerance{
				Match:  specopsmut.ReplacedBy(PUSH(precompileResultBytes + 1)),
				Reason: "at most RETURNDATASIZE bytes are copied",
			}),
		), // success
		stack.ExpectDepth(3), // [payloadPos, payloadLen, success]

		// A missing precompile returns nothing, so this fails closed. Return
		// data overwrites memory [0,32), which otherwise starts with v ≠ 0, so
		// it can't be mistaken for 1, the precompile's validity flag.
		Fn(MSTORE,
			PUSH0,
			Fn(
				specopsmut.Tolerate(MUL, specopsmut.Tolerance{
					Match:  specopsmut.ReplacedBy(DIV),
					Reason: "the multiplier is 0 or 1, and DIV by 0 returns 0",
				}),
				Fn(SHL, // magicValue
					PUSH(wordBits-bits(selectorBytes)),
					PUSHSelector(isValidSignatureSig),
				),
				Fn(AND, // 1 iff all true, so MUL keeps or zeroes magicValue
					specopsmut.Tolerate(stackSuccess, // STATICCALL did not revert
						specopsmut.Tolerance{
							Match:  specopsmut.ReplacedBy(Inverted(DUP4)),
							Reason: "the precompile never reverts with 32 bytes of return data so the success check is defence in depth",
						},
						specopsmut.Tolerance{
							Match:  specopsmut.Swapped(),
							Reason: "the success flag is then duplicated from the result of AND, leaving an unused stack item",
						},
					),
					Fn(
						specopsmut.Tolerate(AND,
							specopsmut.Tolerance{Match: specopsmut.ReplacedBy(OR), Reason: mloadCheckIsRedundant},
							specopsmut.Tolerance{Match: specopsmut.Swapped(), Reason: mloadCheckIsRedundant},
						),
						Fn(EQ, RETURNDATASIZE, PUSH(precompileResultBytes)),
						Fn( // valid signature per precompile result
							specopsmut.Tolerate(EQ, specopsmut.Tolerance{Match: specopsmut.Swapped(), Reason: mloadCheckIsRedundant}),
							Fn(MLOAD, PUSH0),
							PUSH(1),
						),
					),
				),
			),
		),
		Fn(RETURN, PUSH0, PUSH(wordBytes)),

		Label(typedKeyPos),
		Raw{keyType},
		Raw(pk.Bytes()),
	}, nil
}

// InitCode returns the init code of a Qey that verifies ML-DSA signatures by
// pk, by calling the [github.com/ava-labs/libevm/x/mldsaevm.Precompile] at the
// specified address. The public key is stored in the Qey's own code, coupling
// the Qey's address to a single public key.
//
// `isValidSignature(bytes32 hash, bytes signature)` returns the ERC-1271
// magic value if `signature`, as returned by [Signature], is valid over
// `hash`, otherwise it returns zero. All other calls revert, as do any call or
// deployment with non-zero value.
func InitCode(pk *mldsa.PublicKey, precompile common.Address) ([]byte, error) {
	rt, err := runtimeCode(pk, precompile)
	if err != nil {
		return nil, err
	}
	runtime, err := rt.Compile()
	if err != nil {
		return nil, fmt.Errorf("compiling runtime code: %v", err)
	}

	const (
		runtimeStart = Label("runtime")
		deploy       = JUMPDEST("deploy")
	)
	n := len(runtime)

	init := Code{
		Fn(JUMPI,
			PUSH(deploy),
			Fn(AND,
				Fn(ISZERO, CALLVALUE),
				// Only fails if something other than InitCode(), e.g. a factory,
				// replaces pk with bytes of the wrong length.
				Fn(EQ,
					CODESIZE,
					Fn(ADD, PUSH(runtimeStart), PUSH(n)),
				),
			),
		),
		stack.ExpectDepth(0),
		// else
		Fn(REVERT, PUSH0, PUSH0),

		JUMPDEST(deploy), stack.SetDepth(0),
		Fn(CODECOPY, PUSH0, PUSH(runtimeStart), PUSH(n)),
		Fn(RETURN, PUSH0, PUSH(n)),

		// Tags are absolute so the runtime code is compiled independently
		// otherwise its JUMPDESTs would be offset by the constructor.
		Label(runtimeStart),
		Raw(runtime),
	}
	return init.Compile()
}

// CodeHash returns the hash of the code deployed by [InitCode] with the same
// arguments.
func CodeHash(pk *mldsa.PublicKey, precompile common.Address) (common.Hash, error) {
	rt, err := runtimeCode(pk, precompile)
	if err != nil {
		return common.Hash{}, err
	}
	runtime, err := rt.Compile()
	if err != nil {
		return common.Hash{}, err
	}
	return crypto.Keccak256Hash(runtime), nil
}

// Signature returns the `signature` argument for `isValidSignature()`,
// which is the concatenation of:
//
//   - s bytes: the signature, where s is [mldsa.Parameters.SignatureSize];
//   - 1 byte: c, the length of the context string; and
//   - c bytes: the context string.
//
// The message signed MUST be the `bytes32` hash argument.
func Signature(p mldsa.Parameters, sig []byte, context string) ([]byte, error) {
	if n := p.SignatureSize(); len(sig) != n {
		return nil, fmt.Errorf("%s signature of length %d; MUST be %d", p, len(sig), n)
	}
	if n := len(context); n > 255 {
		return nil, fmt.Errorf("context of length %d exceeds FIPS 204 maximum of 255", n)
	}
	return slices.Concat(sig, []byte{byte(len(context))}, []byte(context)), nil
}
