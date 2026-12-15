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
)

// maxContextLength is the maximum length of a context string, as defined by
// FIPS 204 (ML-DSA) and FIPS 205 (SLH-DSA).
const maxContextLength = 255

// Precompile is a stateless EVM precompile that verifies ML-DSA signatures.
// It implements the libevm `vm.PrecompiledContract` interface.
//
// Input is the concatenation of:
//
//   - 1 byte: the parameter-set selector: 44, 65, or 87 for ML-DSA-44,
//     ML-DSA-65, or ML-DSA-87, respectively;
//   - p bytes: the public key, where p is [mldsa.Parameters.PublicKeySize];
//   - 1 byte: c, the length of the context string;
//   - c bytes: the context string;
//   - s bytes: the signature, where s is [mldsa.Parameters.SignatureSize]; and
//   - all remaining bytes: the message.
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
	var sc S
	if len(input) == 0 {
		return 0, false
	}
	params, ok := sc.params(input[0])
	if !ok {
		return 0, false
	}
	base, ok := sc.baseGas(params)
	if !ok {
		return 0, false
	}

	p, s := params.PublicKeySize(), params.SignatureSize()
	if len(input) <= 1+p {
		return 0, false
	}
	c := int(input[1+p])
	n := len(input) - (1 + p + 1 + c + s)
	if n < 0 {
		return 0, false
	}
	return base + sc.gasPerMessageWord()*uint64((n+31)/32), true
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
	if len(input) == 0 {
		return false
	}
	var sc Scheme
	params, ok := sc.params(input[0])
	if !ok {
		return false
	}
	input = input[1:]

	p, s := params.PublicKeySize(), params.SignatureSize()
	if len(input) < p+1 {
		return false
	}
	pub, c := input[:p], int(input[p])
	input = input[p+1:]

	if len(input) < c+s {
		return false
	}
	context, sig, msg := sc.ctx(input[:c]), input[c:c+s], sc.msg(input[c+s:])

	pk, err := sc.pk(params, pub)
	if err != nil {
		return false
	}
	return sc.verify(pk, msg, sig, context)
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
		[]byte{byte(len(context))}, []byte(context),
		sig, msg,
	), nil
}
