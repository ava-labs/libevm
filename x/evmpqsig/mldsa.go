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
	"fmt"

	"github.com/ava-labs/libevm/x/evmpqsig/internal/mldsautils"
	"github.com/ava-labs/libevm/x/evmpqsig/internal/paramset"
)

// MLDSA is a FIPS 204 implementation of [Scheme]. The zero value is ready to
// use.
type MLDSA struct{ sealed }

// MLDSAPrecompile is the [Precompile] for ML-DSA (FIPS 204).
//
// The parameter-set selector is 44, 65, or 87 for ML-DSA-44, ML-DSA-65, or
// ML-DSA-87, respectively. Solidity callers SHOULD use `MLDSA.input()` from
// MLDSA.sol, in this package's directory, which checks the length of the public
// key.
//
// Verification is that of FIPS 204 except that no signature is valid for a
// public key whose t1 component is zero.
//
// See [Input] for building input.
type MLDSAPrecompile = Precompile[
	MLDSA,
	*mldsa.PublicKey,
	[]byte, // message
	string, // context
	mldsa.Parameters,
]

// Name implements the respective method on the [KeyScheme] interface.
func (MLDSA) Name() string {
	return "ML-DSA"
}

func (MLDSA) params(s byte) (mldsa.Parameters, bool) {
	return paramset.FromSelector(s)
}

// ParamSetOf implements the respective method on the [KeyScheme] interface.
func (MLDSA) ParamSetOf(pk *mldsa.PublicKey) (byte, ParamSet, error) {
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
	if mldsautils.ZeroPublicKeyBytes(pub) {
		return nil, mldsautils.ErrZeroPublicKey
	}
	return mldsa.NewPublicKey(params, pub)
}

// MarshalPK implements the respective method on the [KeyScheme] interface. It
// returns an error if pk's t1 component is zero.
func (MLDSA) MarshalPK(pk *mldsa.PublicKey) ([]byte, error) {
	if mldsautils.ZeroPublicKey(pk) {
		return nil, mldsautils.ErrZeroPublicKey
	}
	return pk.Bytes(), nil
}

func (MLDSA) verify(pk *mldsa.PublicKey, msg, sig []byte, context string) bool {
	return mldsa.Verify(pk, msg, sig, &mldsa.Options{Context: context}) == nil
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
