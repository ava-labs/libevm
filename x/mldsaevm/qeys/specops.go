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

	"github.com/ethereum/go-ethereum/common"

	. "github.com/arr4n/specops" //lint:ignore ST1001 SpecOps DSL is designed to be dot-imported
	"github.com/arr4n/specops/stack"

	"github.com/ava-labs/libevm/x/mldsaevm/internal/mut"
	"github.com/ava-labs/libevm/x/mldsaevm/internal/paramset"
)

// runtimeCode returns the runtime code, which ends with v || pk || c ||
// context, the prefix of the precompile input.
func runtimeCode(pk *mldsa.PublicKey, context string, precompile common.Address) (Code, error) {
	params := pk.Parameters()
	keyType, ok := paramset.Selector(params)
	if !ok {
		return nil, fmt.Errorf("unsupported ML-DSA parameters %s", params)
	}
	if n := len(context); n > maxContextLength {
		return nil, fmt.Errorf("context of length %d exceeds FIPS 204 maximum of %d", n, maxContextLength)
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
	// 4+payloadOffset+32 | sig           | payloadLen
	const (
		wordBits              = 256
		wordBytes             = wordBits / 8
		selectorPos           = 0
		selectorBytes         = 4
		hashPos               = selectorPos + selectorBytes
		hashBytes             = wordBytes
		payloadOffsetPos      = hashPos + hashBytes
		payloadLenBytes       = wordBytes
		precompileResultBytes = wordBytes
	)
	bits := func(bytes int) int { return 8 * bytes }

	const (
		stackPayloadPos = Inverted(DUP1) + iota
		stackSuccess
	)
	pushPayloadPos := Code{
		stack.ExpectDepth(0),
		Fn(ADD,
			PUSH(selectorBytes+payloadLenBytes),      // 4 + 32
			Fn(CALLDATALOAD, PUSH(payloadOffsetPos)), // payloadOffset
		), // payloadPos
	}

	const (
		isValidSignatureSig = "isValidSignature(bytes32,bytes)"
		inputPrefixPos      = Label("v || pk || c || context")
		sigCheckJumpDest    = JUMPDEST("isValidSignature")
		lengthOK            = JUMPDEST("payload length OK")
	)
	inputPrefixLen := 1 + params.PublicKeySize() + 1 + len(context) // v || pk || c || context
	sigLen := params.SignatureSize()

	// [mut.Fn] is identical to [specops.Fn] when no mutation tolerances are
	// necessary, and will eventually replace it upstream anyway. Shadowing the
	// identifier mirrors this behaviour without polluting all call sites with
	// the `mut` prefix.
	Fn := mut.Fn

	return Code{
		Fn(JUMPI,
			PUSH(sigCheckJumpDest),
			Fn(AND,
				Fn(ISZERO, CALLVALUE),
				Fn(EQ,
					Fn(
						mut.Tolerate(SHR, mut.ReplacedBy(SAR).Because("the selector's most significant bit is 0 so it can't be matched by a sign-extended word")),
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
			mut.Tolerate(PUSH0, mut.ReplacedBy(mut.Any()).Because("the offset of zero-length data is irrelevant")),
			PUSH0,
		),

		JUMPDEST(sigCheckJumpDest), stack.SetDepth(0),
		pushPayloadPos,
		stack.ExpectDepth(1), // [payloadPos]

		// The precompile treats all bytes after the signature as the message so
		// any trailing bytes would act as a prefix to the hash.
		Fn(JUMPI,
			PUSH(lengthOK),
			Fn(EQ,
				Fn(CALLDATALOAD, Fn(SUB, stackPayloadPos, PUSH(payloadLenBytes))), // payloadLen
				PUSH(sigLen),
			),
		),
		stack.ExpectDepth(1), // [payloadPos]
		// else
		Fn(RETURN, // zero, i.e. not the magic value
			mut.Tolerate(PUSH0, mut.ReplacedBy(mut.Any()).Because("memory is yet to be written so is all zero")),
			PUSH(wordBytes),
		),

		JUMPDEST(lengthOK), stack.SetDepth(1), // [payloadPos]
		// Precompile input: v || pk || c || context || sig || hash, written
		// from the end so that an over-long write is overwritten by the next.
		mut.ToleratePermute(
			"the input prefix (v || pk || c || context), the signature, and the hash are written to disjoint memory",
			Fn(MSTORE, PUSH(inputPrefixLen+sigLen), Fn(CALLDATALOAD, PUSH(hashPos))),
			Fn(CALLDATACOPY, PUSH(inputPrefixLen), stackPayloadPos, PUSH(sigLen)),
			Fn(CODECOPY, PUSH0, PUSH(inputPrefixPos), PUSH(inputPrefixLen)),
		),
		Fn(STATICCALL,
			mut.Tolerate(GAS, mut.ReplacedBy(mut.Any()).Because("the precompile is yet to be priced so any amount of gas suffices")),
			PUSH(precompile),
			PUSH0, PUSH(inputPrefixLen+sigLen+hashBytes),
			PUSH0,
			mut.Tolerate(PUSH(precompileResultBytes), mut.ReplacedBy(PUSH(precompileResultBytes+1)).Because("at most RETURNDATASIZE bytes are copied")),
		), // success
		stack.ExpectDepth(2), // [payloadPos, success]

		// A missing precompile returns nothing, so this fails closed. Return
		// data overwrites memory [0,32), which otherwise starts with v ≠ 0, so
		// it can't be mistaken for 1, the precompile's validity flag.
		Fn(MSTORE,
			PUSH0,
			Fn(
				mut.Tolerate(MUL, mut.ReplacedBy(DIV).Because("the multiplier is 0 or 1, and DIV by 0 returns 0")),
				Fn(SHL, // magicValue
					PUSH(wordBits-bits(selectorBytes)),
					PUSHSelector(isValidSignatureSig),
				),
				Fn( // 1 iff all true, so MUL keeps or zeroes magicValue
					mut.Swappable(AND).
						With(stackSuccess). // STATICCALL did not revert
						Because("AND instead consumes the success flag directly and DUP copies the identical result, leaving an unused stack item"),
					Fn(
						mut.Swappable(AND).
							With(Fn(EQ, RETURNDATASIZE, PUSH(precompileResultBytes))).
							Because("AND instead combines the success flag with the MLOAD check, which DUP copies for the outer AND with an identical result, leaving an unused stack item"),
						Fn(EQ, Fn(MLOAD, PUSH0), PUSH(1)), // valid signature per precompile result
					),
				),
			),
		),
		Fn(RETURN, PUSH0, PUSH(wordBytes)),

		Label(inputPrefixPos),
		Raw{keyType},
		Raw(pk.Bytes()),
		Raw{byte(len(context))},
		Raw(context),
	}, nil
}

// initCode returns the init code, which ends with runtime. The constructor
// reverts if the code size is unexpected or if the call value is non-zero.
func initCode(runtime []byte) Code {
	const (
		runtimeStart = Label("runtime")
		deploy       = JUMPDEST("deploy")
	)
	n := len(runtime)

	return Code{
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
}
