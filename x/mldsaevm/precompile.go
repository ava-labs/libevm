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

package mldsaevm

import (
	"crypto/mldsa"
	"fmt"
	"slices"

	"github.com/holiman/uint256"
)

// maxContextLength is the maximum length of a context string, as defined by
// FIPS 204 (ML-DSA) and FIPS 205 (SLH-DSA).
const maxContextLength = 255

// wordBytes is the length of a length word in the input to [Precompile].
const wordBytes = 32

// Precompile is a stateless EVM precompile that verifies ML-DSA signatures.
// It implements the libevm `vm.PrecompiledContract` interface.
//
// Input is the concatenation of:
//
//   - 1 byte: the parameter-set selector: 44, 65, or 87 for ML-DSA-44,
//     ML-DSA-65, or ML-DSA-87, respectively;
//   - p bytes: the public key, where p is [mldsa.Parameters.PublicKeySize];
//   - 32 bytes: c, the length of the context string, which MUST NOT exceed 255;
//   - c bytes: the context string;
//   - 32 bytes: s, the length of the signature, which MUST equal
//     [mldsa.Parameters.SignatureSize];
//   - s bytes: the signature; and
//   - all remaining bytes: the message.
//
// Lengths are big-endian 32-byte words, as in both ABI encoding and Solidity's
// in-memory representation of `bytes`, so Solidity can build input with
// `abi.encodePacked(v, pk, context.length, context, sig.length, sig, msg)`. The
// explicit signature length makes the boundary between signature and message
// unambiguous: input that moves bytes across it is rejected instead of being
// verified as a different split of the same bytes.
//
// If the signature is valid, Run returns a 32-byte word equal to 1, otherwise
// it returns empty output. Verification is that of FIPS 204 except that no
// signature is valid for a public key for which [ZeroPublicKey] returns true.
// Malformed input is treated as an invalid signature and no error is ever
// returned. Empty output on failure means that a call to an address without
// the precompile fails closed.
//
// See [Input] for building input.
type Precompile = SchemePrecompile[
	mlDSA,
	*mldsa.PublicKey,
	[]byte, // message
	string, // context
	mldsa.Parameters,
]

// SchemePrecompile is the signature-scheme-agnostic implementation of
// [Precompile]. It exists to allow internal experimentation with schemes other
// than ML-DSA (e.g. SLH-DSA) using shared code.
type SchemePrecompile[
	Scheme scheme[PK, Msg, Ctx, Params],
	PK, Msg, Ctx any,
	Params paramSet,
] struct{}

type (
	scheme[PK, Msg, Ctx any, Params paramSet] interface {
		params(byte) (Params, bool)
		paramSetOf(PK) (byte, Params, error)
		ctx([]byte) Ctx
		msg([]byte) Msg
		pk(Params, []byte) (PK, error)
		marshalPK(PK) ([]byte, error)
		verify(PK, Msg, []byte, Ctx) bool

		invalidInputGas() uint64
		baseGas(Params) (uint64, bool)
		gasPerMessageWord() uint64
	}

	paramSet interface {
		PublicKeySize() int
		SignatureSize() int
		String() string
	}
)

// RequiredGas returns the gas cost of calling the precompile with the input: a
// base cost for the parameter set plus a cost per 32-byte word of the message.
// Invalid input is charged a fixed cost, which for [Precompile] is the lowest
// base cost.
func (p SchemePrecompile[S, PK, Msg, Ctx, Params]) RequiredGas(input []byte) uint64 {
	g, ok := p.requiredGas(input)
	if !ok {
		var sc S
		return sc.invalidInputGas()
	}
	return g
}

func (SchemePrecompile[S, PK, Msg, Ctx, Params]) requiredGas(input []byte) (uint64, bool) {
	in, ok := parse[S](input)
	if !ok {
		return 0, false
	}
	var sc S
	base, ok := sc.baseGas(in.params)
	if !ok {
		return 0, false
	}
	return base + sc.gasPerMessageWord()*uint64((len(in.msg)+31)/32), true
}

// Run verifies the signature encoded in the input; see [Precompile].
func (SchemePrecompile[S, PK, Msg, Ctx, Params]) Run(input []byte) ([]byte, error) {
	if !verify[S](input) {
		return nil, nil
	}
	return []byte{31: 1}, nil
}

// verify returns whether input, as described by [Precompile], encodes a valid
// signature.
func verify[
	Scheme scheme[PK, Msg, Ctx, Params],
	PK, Msg, Ctx any,
	Params paramSet,
](input []byte) bool {
	in, ok := parse[Scheme](input)
	if !ok {
		return false
	}
	var sc Scheme
	pk, err := sc.pk(in.params, in.pub)
	if err != nil {
		return false
	}
	return sc.verify(pk, sc.msg(in.msg), in.sig, sc.ctx(in.context))
}

// parsedInput is input, as described by [Precompile], split into its parts.
type parsedInput[Params paramSet] struct {
	params                 Params
	pub, context, sig, msg []byte
}

// parse splits input, as described by [Precompile], into its parts. It returns
// false if the input is malformed, including if either length word is invalid.
func parse[
	Scheme scheme[PK, Msg, Ctx, Params],
	PK, Msg, Ctx any,
	Params paramSet,
](input []byte) (parsedInput[Params], bool) {
	var (
		sc  Scheme
		out parsedInput[Params]
	)
	if len(input) == 0 {
		return out, false
	}
	params, ok := sc.params(input[0])
	if !ok {
		return out, false
	}
	out.params = params
	input = input[1:]

	p, s := params.PublicKeySize(), params.SignatureSize()
	if len(input) < p+wordBytes {
		return out, false
	}
	out.pub = input[:p]
	c, ok := lengthWord(input[p:p+wordBytes], maxContextLength)
	if !ok {
		return out, false
	}
	input = input[p+wordBytes:]

	if len(input) < c+wordBytes {
		return out, false
	}
	out.context = input[:c]
	if n, ok := lengthWord(input[c:c+wordBytes], s); !ok || n != s {
		return out, false
	}
	input = input[c+wordBytes:]

	if len(input) < s {
		return out, false
	}
	out.sig, out.msg = input[:s], input[s:]
	return out, true
}

// lengthWord returns the big-endian, 32-byte word as an int, and true iff it
// doesn't exceed limit.
func lengthWord(word []byte, limit int) (int, bool) {
	var n uint256.Int
	n.SetBytes32(word)
	if !n.IsUint64() || n.Uint64() > uint64(limit) {
		return 0, false
	}
	return int(n.Uint64()), true
}

// lengthWordOf is the inverse of [lengthWord].
func lengthWordOf(n int) []byte {
	w := uint256.NewInt(uint64(n)).Bytes32()
	return w[:]
}

// Input returns input for [Precompile] that verifies sig as a
// signature over msg, with the context string, by pk.
func Input(pk *mldsa.PublicKey, sig []byte, context string, msg []byte) ([]byte, error) {
	return input[mlDSA](pk, sig, context, msg)
}

func input[
	Scheme scheme[PK, Msg, Ctx, Params],
	PK, Msg any,
	Ctx interface{ ~string | ~[]byte },
	Params paramSet,
](pk PK, sig []byte, context Ctx, msg []byte) ([]byte, error) {
	var sc Scheme
	sel, params, err := sc.paramSetOf(pk)
	if err != nil {
		return nil, err
	}
	if n := params.SignatureSize(); len(sig) != n {
		return nil, fmt.Errorf("%s signature of length %d; MUST be %d", params.String(), len(sig), n)
	}
	if n := len(context); n > maxContextLength {
		return nil, fmt.Errorf("context of length %d exceeds maximum of %d", n, maxContextLength)
	}
	pub, err := sc.marshalPK(pk)
	if err != nil {
		return nil, err
	}
	return slices.Concat(
		[]byte{sel}, pub,
		lengthWordOf(len(context)), []byte(context),
		lengthWordOf(len(sig)), sig,
		msg,
	), nil
}
