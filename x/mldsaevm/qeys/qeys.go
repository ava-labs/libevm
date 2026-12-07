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
)

// InitCode returns the init code of a Qey that verifies ML-DSA signatures by
// pk, by calling the [github.com/ava-labs/libevm/x/mldsaevm.Precompile] at the
// specified address. The public key is stored in the Qey's own code, coupling
// the Qey's address to a single public key.
//
// `isValidSignature(bytes32 hash, bytes signature)` returns the ERC-1271
// magic value if `signature`, as returned by [Signature], is valid over
// `hash`, otherwise it returns zero. All other calls revert.
func InitCode(pk *mldsa.PublicKey, precompile common.Address) ([]byte, error) {
	init, err := initCode(pk.Parameters(), precompile)
	if err != nil {
		return nil, err
	}
	return slices.Concat(init, pk.Bytes()), nil
}

// CodeHash returns the hash of the code deployed by [InitCode] with the same
// arguments.
func CodeHash(pk *mldsa.PublicKey, precompile common.Address) (common.Hash, error) {
	rt, err := runtimeCode(pk.Parameters(), precompile)
	if err != nil {
		return common.Hash{}, err
	}
	runtime, err := rt.Compile()
	if err != nil {
		return common.Hash{}, err
	}
	return crypto.Keccak256Hash(runtime, pk.Bytes()), nil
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

// initCode returns the init code without the constructor argument, pk. The
// constructor reverts if the argument has the wrong length.
func initCode(params mldsa.Parameters, precompile common.Address) ([]byte, error) {
	rt, err := runtimeCode(params, precompile)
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
	n := len(runtime) + params.PublicKeySize() // runtime || pk

	init := Code{
		Fn(JUMPI,
			PUSH(deploy),
			Fn(AND,
				Fn(ISZERO, CALLVALUE),
				Fn(EQ,
					CODESIZE,
					Fn(ADD, PUSH(runtimeStart), PUSH(n)),
				),
			),
		),
		stack.ExpectDepth(0), // JUMPI consumes everything
		// else
		Fn(REVERT, PUSH0, PUSH0),

		JUMPDEST(deploy),
		stack.SetDepth(0), // Mirrors [stack.ExpectDepth] after respective JUMPI
		Fn(CODECOPY, PUSH0, PUSH(runtimeStart), PUSH(n)),
		Fn(RETURN, PUSH0, PUSH(n)),

		// Tags are absolute so the runtime code is compiled independently
		// otherwise its JUMPDESTs would be offset by the constructor.
		Label(runtimeStart),
		Raw(runtime),
	}
	return init.Compile()
}

// runtimeCode returns the runtime code, which ends with the parameter-set
// selector, v, and expects the constructor to append pk.
func runtimeCode(params mldsa.Parameters, precompile common.Address) (Code, error) {
	variant, ok := paramset.Selector(params)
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
		wordBits         = 256
		wordBytes        = wordBits / 8
		selectorPos      = 0
		selectorBytes    = 4
		hashPos          = selectorPos + selectorBytes
		hashBytes        = wordBytes
		payloadOffsetPos = hashPos + hashBytes
		payloadLenBytes  = wordBytes
		contextLenBytes  = 1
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
		pubKey              = Label("v || pk")
		sigCheckJumpDest    = JUMPDEST("isValidSignature")
		lengthOK            = JUMPDEST("payload length OK")
	)
	var (
		keyLen = 1 + params.PublicKeySize() // v || pk
	)

	return Code{
		Fn(JUMPI,
			PUSH(sigCheckJumpDest),
			Fn(AND,
				Fn(ISZERO, CALLVALUE),
				Fn(EQ,
					Fn(SHR,
						PUSH(wordBits-bits(selectorBytes)),
						Fn(CALLDATALOAD, PUSH0),
					),
					PUSHSelector(isValidSignatureSig),
				),
			),
		),
		stack.ExpectDepth(0), // JUMPI consumes everything
		// else
		Fn(REVERT, PUSH0, PUSH0),

		JUMPDEST(sigCheckJumpDest),
		stack.SetDepth(0), // Mirrors [stack.ExpectDepth] after respective JUMPI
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
		stack.ExpectDepth(2), // JUMPI pushes and pops the same number
		// else
		Fn(RETURN, PUSH0, PUSH(32)), // zero, i.e. not the magic value

		JUMPDEST(lengthOK),
		stack.SetDepth(2), // Mirrors [stack.ExpectDepth] after respective JUMPI
		// Precompile input: v || pk || sig || c || context || hash
		Fn(CODECOPY, PUSH0, PUSH(pubKey), PUSH(keyLen)),
		Fn(CALLDATACOPY, PUSH(keyLen), stackPayloadPos, stackPayloadLen),
		Fn(MSTORE,
			Fn(ADD, PUSH(keyLen), stackPayloadLen),
			Fn(CALLDATALOAD, PUSH(hashPos)),
		),
		Fn(STATICCALL,
			GAS,
			PUSH(precompile),
			PUSH0, Fn(ADD, PUSH(keyLen+32), stackPayloadLen),
			PUSH0, PUSH(32),
		), // success
		stack.ExpectDepth(3), // [payloadPos, payloadLen, success]

		// The precompile returns empty output on failure so a missing precompile
		// fails closed. The returned word is written over `v`, which is never 1.
		Fn(MSTORE,
			PUSH0,
			Fn(MUL,
				Fn(SHL,
					PUSH(wordBits-bits(selectorBytes)),
					PUSHSelector(isValidSignatureSig),
				),
				Fn(AND,
					stackSuccess,
					Fn(AND,
						Fn(EQ, RETURNDATASIZE, PUSH(32)),
						Fn(EQ, Fn(MLOAD, PUSH0), PUSH(1)),
					),
				),
			),
		),
		Fn(RETURN, PUSH0, PUSH(32)),

		Label(pubKey),
		Raw{variant},
	}, nil
}
