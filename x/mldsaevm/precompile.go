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

// maxContextLength is the maximum length of an ML-DSA context string, as
// defined by FIPS 204.
const maxContextLength = 255

// Precompile is a stateless EVM precompile that verifies ML-DSA signatures.
// It implements the go-ethereum `vm.PrecompiledContract` interface, and its
// equivalent in libevm.
//
// Input is the concatenation of:
//
//   - 1 byte: the parameter-set selector; see [Selector];
//   - p bytes: the public key, where p is [mldsa.Parameters.PublicKeySize];
//   - s bytes: the signature, where s is [mldsa.Parameters.SignatureSize];
//   - 1 byte: c, the length of the context string;
//   - c bytes: the context string; and
//   - all remaining bytes: the message.
//
// If the signature is valid, Run returns a 32-byte word equal to 1, otherwise
// it returns empty output. Malformed input is treated as an invalid signature
// and no error is ever returned. Empty output on failure means that a call to
// an address without the precompile fails closed.
//
// See [PrecompileInput] for building input.
type Precompile struct{}

var bySelector = map[byte]mldsa.Parameters{
	44: mldsa.MLDSA44(),
	65: mldsa.MLDSA65(),
	87: mldsa.MLDSA87(),
}

// Selector returns the byte that selects the parameter set in [Precompile]
// input: 44, 65, or 87 for ML-DSA-44, ML-DSA-65, or ML-DSA-87, respectively.
func Selector(p mldsa.Parameters) (byte, bool) {
	for s, q := range bySelector {
		if q == p {
			return s, true
		}
	}
	return 0, false
}

// RequiredGas returns the gas cost of calling the precompile with the input.
func (Precompile) RequiredGas(input []byte) uint64 {
	// TODO(arr4n): determine gas pricing.
	return 0
}

// Run verifies the signature encoded in the input; see [Precompile].
func (Precompile) Run(input []byte) ([]byte, error) {
	if !Verify(input) {
		return nil, nil
	}
	out := make([]byte, 32)
	out[31] = 1
	return out, nil
}

// Verify returns whether input, as described by [Precompile], encodes a valid
// signature.
func Verify(input []byte) bool {
	if len(input) == 0 {
		return false
	}
	params, ok := bySelector[input[0]]
	if !ok {
		return false
	}
	input = input[1:]

	p, s := params.PublicKeySize(), params.SignatureSize()
	if len(input) < p+s+1 {
		return false
	}
	pub, sig := input[:p], input[p:p+s]
	c := int(input[p+s])
	input = input[p+s+1:]

	if len(input) < c {
		return false
	}
	context, msg := input[:c], input[c:]

	pk, err := mldsa.NewPublicKey(params, pub)
	if err != nil {
		return false
	}
	return mldsa.Verify(pk, msg, sig, &mldsa.Options{Context: string(context)}) == nil
}

// PrecompileInput returns input for [Precompile] that verifies sig as a
// signature over msg, with the context string, by pk.
func PrecompileInput(pk *mldsa.PublicKey, sig []byte, context string, msg []byte) ([]byte, error) {
	params := pk.Parameters()
	sel, ok := Selector(params)
	if !ok {
		return nil, fmt.Errorf("unsupported ML-DSA parameters %s", params)
	}
	if n := params.SignatureSize(); len(sig) != n {
		return nil, fmt.Errorf("%s signature of length %d; MUST be %d", params, len(sig), n)
	}
	if n := len(context); n > maxContextLength {
		return nil, fmt.Errorf("context of length %d exceeds maximum of %d", n, maxContextLength)
	}
	return slices.Concat(
		[]byte{sel}, pk.Bytes(), sig,
		[]byte{byte(len(context))}, []byte(context),
		msg,
	), nil
}
