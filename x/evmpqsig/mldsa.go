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

type mlDSA struct{}

var (
	// _          = verify[mlDSA]
	_ paramSet = mldsa.Parameters{}
)

func (mlDSA) params(s byte) (mldsa.Parameters, bool) {
	return paramset.FromSelector(s)
}

func (mlDSA) paramSetOf(pk *mldsa.PublicKey) (byte, mldsa.Parameters, error) {
	params := pk.Parameters()
	sel, ok := paramset.Selector(params)
	if !ok {
		return 0, params, fmt.Errorf("unsupported ML-DSA parameters %s", params)
	}
	return sel, params, nil
}

func (mlDSA) ctx(ctx []byte) string {
	return string(ctx)
}

func (mlDSA) msg(msg []byte) []byte {
	return msg
}

func (mlDSA) pk(params mldsa.Parameters, pub []byte) (*mldsa.PublicKey, error) {
	if zeroMLDSAPublicKey(pub) {
		return nil, errors.New("zero-t1 public key")
	}
	return mldsa.NewPublicKey(params, pub)
}

func (mlDSA) marshalPK(pk *mldsa.PublicKey) ([]byte, error) {
	return pk.Bytes(), nil
}

func (mlDSA) verify(pk *mldsa.PublicKey, msg, sig []byte, context string) bool {
	return mldsa.Verify(pk, msg, sig, &mldsa.Options{Context: context}) == nil
}

// ZeroMLDSAPublicKey reports whether pk's t1 component is zero, i.e. whether every
// byte of its encoding after the 32-byte seed, rho, is zero.
//
// FIPS 204 accepts, for any such key, a signature that anyone can compute
// without the private key. Such a key is unlikely to be chosen deliberately
// but is what a failure to initialise a public key, e.g. in storage or in a
// Quill, results in, so [MLDSAPrecompile] rejects every signature for it. Other keys
// that allow keyless forgery are deliberately not detected; see the README.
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

func (mlDSA) invalidInputGas() uint64 {
	return gasMLDSA44
}

func (mlDSA) gasPerMessageWord() uint64 {
	return gasMLDSAPerMessageWord
}

func (mlDSA) baseGas(params mldsa.Parameters) (uint64, bool) {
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
