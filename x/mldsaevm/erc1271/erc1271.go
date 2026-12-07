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

package erc1271

import (
	"crypto/mldsa"
	"fmt"
	"slices"

	. "github.com/arr4n/specops"
	"github.com/arr4n/specops/stack"
	"github.com/ethereum/go-ethereum/common"
)

// IsValidSignatureSig is the ERC-1271 function signature.
const IsValidSignatureSig = "isValidSignature(bytes32,bytes)"

// MagicValue is the 4-byte selector of [IsValidSignatureSig], returned
// by `isValidSignature()` if a signature is valid.
var MagicValue = [4]byte{0x16, 0x26, 0xba, 0x7e}

// selector returns the byte that selects the parameter set in
// [github.com/ava-labs/libevm/x/mldsaevm.Precompile] input. It deliberately
// duplicates [github.com/ava-labs/libevm/x/mldsaevm.Selector] so this package
// needn't depend on the precompile's module; end-to-end tests detect any
// divergence.
func selector(p mldsa.Parameters) (byte, error) {
	switch p {
	case mldsa.MLDSA44():
		return 44, nil
	case mldsa.MLDSA65():
		return 65, nil
	case mldsa.MLDSA87():
		return 87, nil
	default:
		return 0, fmt.Errorf("unsupported ML-DSA parameters %s", p)
	}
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

// RuntimeCode returns the code of an ERC-1271 contract that verifies signatures
// by calling [github.com/ava-labs/libevm/x/mldsaevm.Precompile] at the
// specified address.
//
// The code ends with `v`, the parameter-set selector, and is incomplete as it
// expects pk to be appended to it, which is performed by the constructor in
// [InitCode]. Calls to `isValidSignature()` copy `v || pk` from the
// contract's own code to avoid `SLOAD` or `EXTCODECOPY`, and to couple the
// contract's address to a single public key.
func RuntimeCode(params mldsa.Parameters, precompile common.Address) (Code, error) {
	v, err := selector(params)
	if err != nil {
		return nil, err
	}

	const (
		pubKey           = Label("v || pk") // pk is appended by the constructor
		isValidSignature = JUMPDEST("isValidSignature")
		lengthOK         = JUMPDEST("signature length OK")
	)
	var (
		keyLen = 1 + params.PublicKeySize() // v || pk
		sigLen = params.SignatureSize()
	)

	return Code{
		Fn(EQ,
			PUSHSelector(IsValidSignatureSig),
			Fn(SHR, PUSH(256-32), Fn(CALLDATALOAD, PUSH0)),
		),
		Fn(JUMPI, PUSH(isValidSignature)),
		Fn(REVERT, PUSH0, PUSH0),

		JUMPDEST(isValidSignature),
		stack.SetDepth(0),
		// Calldata: selector(4) || hash(32) || offset(32) || ...
		// The `bytes` offset is relative to the end of the selector and points
		// to the 32-byte length, which is followed by the data.
		Fn(ADD, PUSH(4+32), Fn(CALLDATALOAD, PUSH(4+32))), // [sigPos]
		Fn(CALLDATALOAD, Fn(SUB, Inverted(DUP1), PUSH(32))),
		stack.ExpectDepth(2), // [sigPos, sigLen]

		// The precompile treats all bytes after the context as the message so
		// `signature` MUST be exactly `sig || c || context`; otherwise any
		// trailing bytes would act as a prefix to the hash.
		Fn(EQ,
			Inverted(DUP2), // sigLen
			Fn(ADD,
				PUSH(sigLen+1),
				Fn(BYTE, PUSH0, Fn(CALLDATALOAD, Fn(ADD, PUSH(sigLen), Inverted(DUP1)))), // c
			),
		),
		Fn(JUMPI, PUSH(lengthOK)),
		Fn(RETURN, PUSH0, PUSH(32)), // zero, i.e. not the magic value

		JUMPDEST(lengthOK),
		stack.SetDepth(2),
		// Precompile input: v || pk || sig || c || context || hash
		Fn(CODECOPY, PUSH0, PUSH(pubKey), PUSH(keyLen)),
		Fn(CALLDATACOPY, PUSH(keyLen), Inverted(DUP1), Inverted(DUP2)),
		Fn(MSTORE,
			Fn(ADD, PUSH(keyLen), Inverted(DUP2)),
			Fn(CALLDATALOAD, PUSH(4)),
		),
		Fn(STATICCALL,
			GAS,
			PUSH(precompile),
			PUSH0, Fn(ADD, PUSH(keyLen+32), Inverted(DUP2)),
			PUSH0, PUSH(32),
		),
		stack.ExpectDepth(3), // [sigPos, sigLen, success]

		// The precompile returns empty output on failure so a missing precompile
		// fails closed. The returned word is written over `v`, which is never 1.
		Fn(AND,
			Fn(EQ, PUSH(32), RETURNDATASIZE),
			Fn(EQ, PUSH(1), Fn(MLOAD, PUSH0)),
		),
		AND,
		Fn(MUL, Fn(SHL, PUSH(256-32), PUSH(MagicValue[:]))),
		Fn(MSTORE, PUSH0),
		Fn(RETURN, PUSH0, PUSH(32)),

		Label(pubKey),
		Raw{v},
	}, nil
}

// InitCode returns the init code of an ERC-1271 contract as described by
// [RuntimeCode]. The constructor argument, which MUST be appended to the init
// code, is a public key with the parameters, i.e. [mldsa.PublicKey.Bytes]. The
// constructor reverts if the argument has the wrong length.
func InitCode(params mldsa.Parameters, precompile common.Address) ([]byte, error) {
	rt, err := RuntimeCode(params, precompile)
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
	n := len(runtime) + params.PublicKeySize() // runtime || pk, where runtime ends in v

	init := Code{
		Fn(EQ, CODESIZE, Fn(ADD, PUSH(runtimeStart), PUSH(n))),
		Fn(JUMPI, PUSH(deploy)),
		Fn(REVERT, PUSH0, PUSH0),

		JUMPDEST(deploy),
		stack.SetDepth(0),
		Fn(CODECOPY, PUSH0, PUSH(runtimeStart), PUSH(n)),
		Fn(RETURN, PUSH0, PUSH(n)),

		// Tags are absolute so the runtime code is compiled independently
		// otherwise its JUMPDESTs would be offset by the constructor.
		Label(runtimeStart),
		Raw(runtime),
	}
	return init.Compile()
}

// DeploymentData returns the init code, as described by [InitCode], with its
// constructor argument appended.
func DeploymentData(pk *mldsa.PublicKey, precompile common.Address) ([]byte, error) {
	init, err := InitCode(pk.Parameters(), precompile)
	if err != nil {
		return nil, err
	}
	return slices.Concat(init, pk.Bytes()), nil
}
