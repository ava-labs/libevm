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

package quill

import (
	"fmt"

	"github.com/arr4n/specops/mut"
	"github.com/arr4n/specops/stack"
	"github.com/ethereum/go-ethereum/common"
	"github.com/holiman/uint256"

	"github.com/ava-labs/libevm/x/evmpqsig"

	. "github.com/arr4n/specops" //lint:ignore ST1001 SpecOps DSL is designed to be dot-imported
)

// runtimeCode returns the runtime code, which ends with v || pk || c ||
// context, the prefix of the precompile input, where c is a 32-byte word.
func runtimeCode[
	S evmpqsig.Scheme[PK, Msg, Ctx, Params],
	PK, Msg any,
	Ctx evmpqsig.DomainSeparator,
	Params evmpqsig.ParamSet,
](pk PK, context Ctx, precompile common.Address) (Code, error) {
	var sc S
	keyType, params, err := sc.ParamSetOf(pk)
	if err != nil {
		return nil, err
	}
	pkBytes, err := sc.MarshalPK(pk)
	if err != nil {
		return nil, fmt.Errorf("marshalling %s public key: %w", params.String(), err)
	}
	if n, want := len(pkBytes), params.PublicKeySize(); n != want {
		return nil, fmt.Errorf("%s public key marshalled to %d bytes; MUST be %d", params.String(), n, want)
	}
	if n := len(context); n > maxContextLength {
		return nil, fmt.Errorf("context of length %d exceeds %s maximum of %d", n, sc.Name(), maxContextLength)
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
		isValidSignatureSig = "isValidSignature(bytes32,bytes)"
		inputPrefixPos      = Label("v || pk || c || context")
		sigCheckJumpDest    = JUMPDEST("isValidSignature")
	)
	inputPrefixLen := 1 + params.PublicKeySize() + wordBytes + len(context) // v || pk || c || context
	sigLen := params.SignatureSize()

	const stackSuccess = Inverted(DUP1)
	return Code{
		Fn(JUMPI,
			PUSH(sigCheckJumpDest),
			Fn(AND,
				Fn(ISZERO, CALLVALUE),
				Fn(EQ,
					Fn(
						SHR.Tolerate(mut.ReplacedBy(SAR).Because("the selector's most significant bit is 0 so it can't be matched by a sign-extended word")),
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
			PUSH0.Tolerate(mut.ReplacedBy(mut.Any()).Because("the offset of zero-length data is irrelevant")),
			PUSH0,
		),

		JUMPDEST(sigCheckJumpDest), stack.SetDepth(0),
		// Precompile input: v || pk || c || context || payloadLen || sig ||
		// hash. The ABI's payloadLen immediately precedes the signature in
		// calldata and is copied along with it, so the precompile rejects a
		// signature of the wrong length, which would otherwise shift trailing
		// bytes into the message. The parts are written to disjoint memory.
		mut.ToleratePermute(
			"the input prefix (v || pk || c || context), the payload length and signature, and the hash are written to disjoint memory",
			Fn(MSTORE, PUSH(inputPrefixLen+payloadLenBytes+sigLen), Fn(CALLDATALOAD, PUSH(hashPos))),
			Fn(CALLDATACOPY,
				PUSH(inputPrefixLen),
				Fn(ADD,
					PUSH(selectorBytes),
					Fn(CALLDATALOAD, PUSH(payloadOffsetPos)), // payloadOffset
				), // payloadLenPos
				PUSH(payloadLenBytes+sigLen),
			),
			Fn(CODECOPY, PUSH0, PUSH(inputPrefixPos), PUSH(inputPrefixLen)),
		),
		Fn(STATICCALL,
			GAS,
			PUSH(precompile),
			PUSH0, PUSH(inputPrefixLen+payloadLenBytes+sigLen+hashBytes),
			PUSH0,
			PUSH(precompileResultBytes).Tolerate(mut.ReplacedBy(PUSH(precompileResultBytes+1)).Because("at most RETURNDATASIZE bytes are copied")),
		), // success
		stack.ExpectDepth(1), // [success]

		// A missing precompile returns nothing, so this fails closed. Return
		// data overwrites memory [0,32), which otherwise starts with v ≠ 0, so
		// it can't be mistaken for 1, the precompile's validity flag.
		Fn(MSTORE,
			PUSH0,
			Fn(
				MUL.Tolerate(mut.ReplacedBy(DIV).Because("the multiplier is 0 or 1, and DIV by 0 returns 0")),
				Fn(SHL, // magicValue
					PUSH(wordBits-bits(selectorBytes)),
					PUSHSelector(isValidSignatureSig),
				),
				Fn( // 1 iff all true, so MUL keeps or zeroes magicValue
					AND.Tolerate(mut.SwappedWithNext().Because("AND instead consumes the success flag directly and DUP copies the identical result, leaving an unused stack item")),
					stackSuccess, // STATICCALL did not revert
					Fn(
						AND.Tolerate(mut.SwappedWithNext().Because("AND instead combines the success flag with the MLOAD check, which DUP copies for the outer AND with an identical result, leaving an unused stack item")),
						Fn(EQ, RETURNDATASIZE, PUSH(precompileResultBytes)),
						Fn(EQ, Fn(MLOAD, PUSH0), PUSH(1)), // valid signature per precompile result
					),
				),
			),
		),
		Fn(RETURN, PUSH0, PUSH(wordBytes)),

		Label(inputPrefixPos),
		Raw{keyType},
		Raw(pkBytes),
		Raw(lengthWord(len(context))),
		Raw(context),
	}, nil
}

// lengthWord returns n as a big-endian, 32-byte word, as used for lengths in
// the precompile input.
func lengthWord(n int) []byte {
	w := uint256.NewInt(uint64(n)).Bytes32()
	return w[:]
}

// initCode returns the init code, which ends with runtime. The constructor
// reverts if the code size is unexpected or if the call value is non-zero.
func initCode(runtime []byte) Code {
	const (
		runtimeStart = Label("runtime")
		deploy       = JUMPDEST("deploy")
	)
	n := len(runtime)

	// Zero public keys are deliberately not rejected here; see the README for
	// the rationale.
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
