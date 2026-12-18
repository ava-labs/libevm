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

// Package mldsautils provides helpers for [crypto/mldsa].
package mldsautils

import (
	"crypto/mldsa"
	"errors"
)

// ErrZeroPublicKey is returned for a public key for which [ZeroPublicKey]
// returns true.
var ErrZeroPublicKey = errors.New("zero ML-DSA public key (t1 = 0)")

// ZeroPublicKey reports whether pk's t1 component is zero, i.e. whether every
// byte of its encoding after the 32-byte seed, rho, is zero.
//
// FIPS 204 accepts, for any such key, a signature that anyone can compute
// without the private key. Such a key is unlikely to be chosen deliberately but
// is what a failure to initialise a public key, e.g. in storage or in a Quill
// Verifier, results in, so [github.com/ava-labs/libevm/x/evmpqsig.MLDSA]
// rejects it, and therefore every signature for it. Other keys that allow
// keyless forgery are deliberately not detected; see the README.
func ZeroPublicKey(pk *mldsa.PublicKey) bool {
	return ZeroPublicKeyBytes(pk.Bytes())
}

// ZeroPublicKeyBytes is equivalent to [ZeroPublicKey] over
// [mldsa.PublicKey.Bytes].
func ZeroPublicKeyBytes(pub []byte) bool {
	for _, b := range pub[32:] {
		if b != 0 {
			return false
		}
	}
	return true
}
