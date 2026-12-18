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

package evmpqsig

import (
	"crypto/mldsa"
	"errors"
	"fmt"

	"github.com/ava-labs/libevm/x/evmpqsig/internal/paramset"
)

// MLDSA is a FIPS 204 implementation of [Scheme]. The zero value is ready to
// use.
type MLDSA struct{}

// MLDSAPrecompile is the [Precompile] for ML-DSA (FIPS 204).
//
// The parameter-set selector is 44, 65, or 87 for ML-DSA-44, ML-DSA-65, or
// ML-DSA-87, respectively. Solidity callers SHOULD use `MLDSA.input()` from
// MLDSA.sol, in this package's directory, which checks the length of the public
// key.
//
// Verification is that of FIPS 204 except that no signature is valid for a
// public key for which [ZeroMLDSAPublicKey] returns true.
//
// See [Input] for building input.
type MLDSAPrecompile = Precompile[
	MLDSA,
	*mldsa.PublicKey,
	[]byte, // message
	string, // context
	mldsa.Parameters,
]

// Name implements the respective method on the [Scheme] interface.
func (MLDSA) Name() string {
	return "ML-DSA"
}

func (MLDSA) params(s byte) (mldsa.Parameters, bool) {
	return paramset.FromSelector(s)
}

// ParamSetOf implements the respective method on the [Scheme] interface.
func (MLDSA) ParamSetOf(pk *mldsa.PublicKey) (byte, mldsa.Parameters, error) {
	params := pk.Parameters()
	sel, ok := paramset.Selector(params)
	if !ok {
		return 0, params, fmt.Errorf("unsupported ML-DSA parameters %s", params)
	}
	return sel, params, nil
}

func (MLDSA) ctx(ctx []byte) string {
	return string(ctx)
}

func (MLDSA) msg(msg []byte) []byte {
	return msg
}

func (MLDSA) pk(params mldsa.Parameters, pub []byte) (*mldsa.PublicKey, error) {
	if zeroMLDSAPublicKey(pub) {
		return nil, ErrZeroMLDSAPublicKey
	}
	return mldsa.NewPublicKey(params, pub)
}

// MarshalPK implements the respective method on the [Scheme] interface. It
// returns [ErrZeroMLDSAPublicKey] if [ZeroMLDSAPublicKey] returns true for pk.
func (MLDSA) MarshalPK(pk *mldsa.PublicKey) ([]byte, error) {
	if ZeroMLDSAPublicKey(pk) {
		return nil, ErrZeroMLDSAPublicKey
	}
	return pk.Bytes(), nil
}

func (MLDSA) verify(pk *mldsa.PublicKey, msg, sig []byte, context string) bool {
	return mldsa.Verify(pk, msg, sig, &mldsa.Options{Context: context}) == nil
}

// ErrZeroMLDSAPublicKey is returned for a public key for which
// [ZeroMLDSAPublicKey] returns true.
var ErrZeroMLDSAPublicKey = errors.New("zero ML-DSA public key (t1 = 0)")

// ZeroMLDSAPublicKey reports whether pk's t1 component is zero, i.e. whether every
// byte of its encoding after the 32-byte seed, rho, is zero.
//
// FIPS 204 accepts, for any such key, a signature that anyone can compute
// without the private key. Such a key is unlikely to be chosen deliberately but
// is what a failure to initialise a public key, e.g. in storage or in a Quill
// Verifier, results in, so [MLDSAPrecompile] rejects every signature for it.
// Other keys that allow keyless forgery are deliberately not detected; see the
// README.
func ZeroMLDSAPublicKey(pk *mldsa.PublicKey) bool {
	return zeroMLDSAPublicKey(pk.Bytes())
}

func zeroMLDSAPublicKey(pub []byte) bool {
	for _, b := range pub[32:] {
		if b != 0 {
			return false
		}
	}
	return true
}

// Gas costs are from a single, preliminary benchmark relative to ecrecover and
// the bn256 pairing. They MUST be verified with further benchmarks before use.
const (
	gasMLDSAPerMessageWord = 6
	gasMLDSA44             = 6_000
	gasMLDSA65             = 8_000
	gasMLDSA87             = 13_000
)

func (MLDSA) invalidInputGas() uint64 {
	return gasMLDSA44
}

func (MLDSA) gasPerMessageWord() uint64 {
	return gasMLDSAPerMessageWord
}

func (MLDSA) baseGas(params mldsa.Parameters) (uint64, bool) {
	switch params {
	case mldsa.MLDSA44():
		return gasMLDSA44, true
	case mldsa.MLDSA65():
		return gasMLDSA65, true
	case mldsa.MLDSA87():
		return gasMLDSA87, true
	default:
		return 0, false
	}
}
