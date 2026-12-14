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

	"github.com/ava-labs/libevm/x/mldsaevm/internal/paramset"
)

// maxContextLength is the maximum length of an ML-DSA context string, as
// defined by FIPS 204.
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
type Precompile struct{}

// Gas costs are from a single, preliminary benchmark relative to ecrecover and
// the bn256 pairing. They MUST be verified with further benchmarks before use.
const (
	gasPerMessageWord = 6
	gasMLDSA44        = 6_000
	gasMLDSA65        = 8_000
	gasMLDSA87        = 13_000
)

// RequiredGas returns the gas cost of calling the precompile with the input: a
// base cost for the parameter set plus a cost per 32-byte word of the message.
// Input without a valid parameter-set selector is charged the lowest base cost.
func (Precompile) RequiredGas(input []byte) uint64 {
	const invalidGas = gasMLDSA44

	if len(input) == 0 {
		return invalidGas
	}
	params, ok := paramset.FromSelector(input[0])
	if !ok {
		return invalidGas
	}

	var base uint64
	switch params {
	case mldsa.MLDSA44():
		base = gasMLDSA44
	case mldsa.MLDSA65():
		base = gasMLDSA65
	case mldsa.MLDSA87():
		base = gasMLDSA87
	default:
		return invalidGas
	}

	p, s := params.PublicKeySize(), params.SignatureSize()
	if len(input) <= 1+p {
		return invalidGas
	}
	c := int(input[1+p])
	n := len(input) - (1 + p + 1 + c + s)
	if n < 0 {
		return invalidGas
	}
	return base + gasPerMessageWord*uint64((n+31)/32)
}

// Run verifies the signature encoded in the input; see [Precompile].
func (Precompile) Run(input []byte) ([]byte, error) {
	if !verify(input) {
		return nil, nil
	}
	return []byte{31: 1}, nil
}

// verify returns whether input, as described by [Precompile], encodes a valid
// signature.
func verify(input []byte) bool {
	if len(input) == 0 {
		return false
	}
	params, ok := paramset.FromSelector(input[0])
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
	context, sig, msg := string(input[:c]), input[c:c+s], input[c+s:]

	pk, err := mldsa.NewPublicKey(params, pub)
	if err != nil || ZeroPublicKey(pk) {
		return false
	}
	return mldsa.Verify(pk, msg, sig, &mldsa.Options{Context: context}) == nil
}

// ZeroPublicKey reports whether pk's t1 component is zero, i.e. whether every
// byte of its encoding after the 32-byte seed, rho, is zero.
//
// FIPS 204 accepts, for any such key, a signature that anyone can compute
// without the private key. Such a key is unlikely to be chosen deliberately
// but is what a failure to initialise a public key, e.g. in storage or in a
// Quill, results in, so [Precompile] rejects every signature for it. Other keys
// that allow keyless forgery are deliberately not detected; see the README.
func ZeroPublicKey(pk *mldsa.PublicKey) bool {
	for _, b := range pk.Bytes()[32:] {
		if b != 0 {
			return false
		}
	}
	return true
}

// Input returns input for [Precompile] that verifies sig as a
// signature over msg, with the context string, by pk.
func Input(pk *mldsa.PublicKey, sig []byte, context string, msg []byte) ([]byte, error) {
	params := pk.Parameters()
	sel, ok := paramset.Selector(params)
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
		[]byte{sel}, pk.Bytes(),
		[]byte{byte(len(context))}, []byte(context),
		sig, msg,
	), nil
}
