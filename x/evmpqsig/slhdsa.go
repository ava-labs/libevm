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

//go:build experimental

package evmpqsig

import (
	"fmt"
	"math"

	"github.com/cloudflare/circl/sign"
	"github.com/cloudflare/circl/sign/slhdsa"
)

type (
	// SLHDSA is an experimental FIPS 205 implementation of [Scheme] that is not
	// safe for use. It will only build with the `experimental` build tag. The
	// zero value is ready to use.
	SLHDSA struct{ sealed }

	// SLHDSAParams implements [ParamSet] for use with [SLHDSA]. The
	// [sign.Scheme] MUST be the one returned by the [slhdsa.ID.Scheme].
	SLHDSAParams struct {
		slhdsa.ID
		sign.Scheme
	}
)

// SLHDSAPrecompile is the experimental [Precompile] for SLH-DSA (FIPS 205),
// which is not safe for use and will only build with the `experimental` build
// tag. The parameter-set selector is the [slhdsa.ID] and gas costs are
// placeholders.
type SLHDSAPrecompile = Precompile[
	SLHDSA,
	*slhdsa.PublicKey,
	*slhdsa.Message,
	[]byte, // context
	SLHDSAParams,
]

// Name implements the respective method on the [KeyScheme] interface.
func (SLHDSA) Name() string {
	return "SLH-DSA"
}

func (SLHDSA) params(s byte) (SLHDSAParams, bool) {
	id := slhdsa.ID(s)
	if !id.IsValid() {
		return SLHDSAParams{}, false
	}
	return SLHDSAParams{id, id.Scheme()}, true
}

// ParamSetOf implements the respective method on the [KeyScheme] interface.
func (SLHDSA) ParamSetOf(pk *slhdsa.PublicKey) (byte, ParamSet, error) {
	if !pk.ID.IsValid() {
		return 0, SLHDSAParams{}, fmt.Errorf("invalid %T(%[1]v)", pk.ID)
	}
	return byte(pk.ID), SLHDSAParams{pk.ID, pk.Scheme()}, nil
}

func (SLHDSA) ctx(ctx []byte) []byte {
	return ctx
}

func (SLHDSA) msg(msg []byte) *slhdsa.Message {
	return slhdsa.NewMessage(msg)
}

func (SLHDSA) pk(algo SLHDSAParams, pub []byte) (*slhdsa.PublicKey, error) {
	pk := &slhdsa.PublicKey{ID: algo.ID}
	if err := pk.UnmarshalBinary(pub); err != nil {
		return nil, err
	}
	return pk, nil
}

// MarshalPK implements the respective method on the [KeyScheme] interface.
func (SLHDSA) MarshalPK(pk *slhdsa.PublicKey) ([]byte, error) {
	return pk.MarshalBinary()
}

func (SLHDSA) verify(pk *slhdsa.PublicKey, msg *slhdsa.Message, sig []byte, context []byte) bool {
	return slhdsa.Verify(pk, msg, sig, context)
}

// TODO: SLH-DSA gas costs are placeholders, pending benchmarks and a decision
// on whether it needs a different cost function.

func (SLHDSA) invalidInputGas() uint64 {
	return math.MaxUint64
}

func (SLHDSA) gasPerMessageWord() uint64 {
	return 0
}

func (SLHDSA) baseGas(SLHDSAParams) (uint64, bool) {
	return 0, true
}
