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
	"fmt"
	"math"

	"github.com/cloudflare/circl/sign"
	"github.com/cloudflare/circl/sign/slhdsa"
)

type slhDSA struct{}

var (
	// _          = verify[slhDSA]
	_ paramSet = slhdsaParams{}
)

type slhdsaParams struct {
	slhdsa.ID
	sign.Scheme
}

func (slhDSA) params(s byte) (slhdsaParams, bool) {
	id := slhdsa.ID(s)
	if !id.IsValid() {
		return slhdsaParams{}, false
	}
	return slhdsaParams{id, id.Scheme()}, true
}

func (slhDSA) paramSetOf(pk *slhdsa.PublicKey) (byte, slhdsaParams, error) {
	if !pk.ID.IsValid() {
		return 0, slhdsaParams{}, fmt.Errorf("invalid %T(%[1]v)", pk.ID)
	}
	return byte(pk.ID), slhdsaParams{pk.ID, pk.Scheme()}, nil
}

func (slhDSA) ctx(ctx []byte) []byte {
	return ctx
}

func (slhDSA) msg(msg []byte) *slhdsa.Message {
	return slhdsa.NewMessage(msg)
}

func (slhDSA) pk(algo slhdsaParams, pub []byte) (*slhdsa.PublicKey, error) {
	pk := &slhdsa.PublicKey{ID: algo.ID}
	if err := pk.UnmarshalBinary(pub); err != nil {
		return nil, err
	}
	return pk, nil
}

func (slhDSA) marshalPK(pk *slhdsa.PublicKey) ([]byte, error) {
	return pk.MarshalBinary()
}

func (slhDSA) verify(pk *slhdsa.PublicKey, msg *slhdsa.Message, sig []byte, context []byte) bool {
	return slhdsa.Verify(pk, msg, sig, context)
}

// TODO: SLH-DSA gas costs are placeholders, pending benchmarks and a decision
// on whether it needs a different cost function.

func (slhDSA) invalidInputGas() uint64 {
	return math.MaxUint64
}

func (slhDSA) gasPerMessageWord() uint64 {
	return 0
}

func (slhDSA) baseGas(slhdsaParams) (uint64, bool) {
	return 0, true
}
