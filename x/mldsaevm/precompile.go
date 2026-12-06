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

// MaxContextLength is the maximum length of an ML-DSA context string.
const MaxContextLength = 255

// Precompile is a stateless EVM precompile that verifies ML-DSA signatures.
// It implements the go-ethereum `vm.PrecompiledContract` interface, and its
// equivalent in libevm.
//
// Input is the concatenation of:
//
//   - 1 byte: the [Variant];
//   - p bytes: the public key, where p is the variant's public-key size;
//   - s bytes: the signature, where s is the variant's signature size;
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
	params, ok := parameters[Variant(input[0])]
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
	v, err := variantOfKey(pk)
	if err != nil {
		return nil, err
	}
	ctxSig, err := SignatureWithContext(v, sig, context)
	if err != nil {
		return nil, err
	}
	return slices.Concat([]byte{byte(v)}, pk.Bytes(), ctxSig, msg), nil
}

func variantOfKey(pk *mldsa.PublicKey) (Variant, error) {
	v, ok := VariantOf(pk.Parameters())
	if !ok {
		return 0, fmt.Errorf("unsupported ML-DSA parameters %s", pk.Parameters())
	}
	return v, nil
}

// SignatureWithContext returns `sig || c || context` where c is the length of
// the context, i.e. the portion of [Precompile] input between the public key
// and the message.
func SignatureWithContext(v Variant, sig []byte, context string) ([]byte, error) {
	if !v.IsValid() {
		return nil, fmt.Errorf("invalid %T %d", v, v)
	}
	if n := v.Parameters().SignatureSize(); len(sig) != n {
		return nil, fmt.Errorf("%s signature of length %d; MUST be %d", v, len(sig), n)
	}
	if n := len(context); n > MaxContextLength {
		return nil, fmt.Errorf("context of length %d exceeds maximum of %d", n, MaxContextLength)
	}
	return slices.Concat(sig, []byte{byte(len(context))}, []byte(context)), nil
}
