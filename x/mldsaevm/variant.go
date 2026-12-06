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

// Package mldsaevm provides an EVM precompile for verifying ML-DSA (FIPS 204)
// signatures, and an ERC-1271 contract that couples a single ML-DSA public key
// to an address by storing the key in the contract's own code.
package mldsaevm

import "crypto/mldsa"

// A Variant identifies an ML-DSA parameter set. Its value is the byte used to
// select the parameter set in precompile input.
type Variant byte

// Supported variants.
const (
	MLDSA44 Variant = 44
	MLDSA65 Variant = 65
	MLDSA87 Variant = 87
)

// Variants returns all supported variants.
func Variants() []Variant {
	return []Variant{MLDSA44, MLDSA65, MLDSA87}
}

type config struct {
	params        mldsa.Parameters
	publicKeySize int
	signatureSize int
}

var configs = map[Variant]config{
	MLDSA44: {mldsa.MLDSA44(), mldsa.MLDSA44PublicKeySize, mldsa.MLDSA44SignatureSize},
	MLDSA65: {mldsa.MLDSA65(), mldsa.MLDSA65PublicKeySize, mldsa.MLDSA65SignatureSize},
	MLDSA87: {mldsa.MLDSA87(), mldsa.MLDSA87PublicKeySize, mldsa.MLDSA87SignatureSize},
}

// VariantOf returns the Variant corresponding to the parameters.
func VariantOf(p mldsa.Parameters) (Variant, bool) {
	for v, c := range configs {
		if c.params == p {
			return v, true
		}
	}
	return 0, false
}

// IsValid returns whether v is a supported variant.
func (v Variant) IsValid() bool {
	_, ok := configs[v]
	return ok
}

// Parameters returns the ML-DSA parameter set identified by v. It panics if v
// is invalid.
func (v Variant) Parameters() mldsa.Parameters { return v.mustConfig().params }

// PublicKeySize returns the length of a public key, in bytes. It panics if v
// is invalid.
func (v Variant) PublicKeySize() int { return v.mustConfig().publicKeySize }

// SignatureSize returns the length of a signature, in bytes. It panics if v is
// invalid.
func (v Variant) SignatureSize() int { return v.mustConfig().signatureSize }

// String returns the name of the parameter set, or "invalid ML-DSA variant".
func (v Variant) String() string {
	c, ok := configs[v]
	if !ok {
		return "invalid ML-DSA variant"
	}
	return c.params.String()
}

func (v Variant) mustConfig() config {
	c, ok := configs[v]
	if !ok {
		panic(v.String())
	}
	return c
}
