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
	"math/rand/v2"
	"testing"

	"github.com/ava-labs/libevm/x/mldsaevm/internal/mldsatest"
	"github.com/cloudflare/circl/sign/slhdsa"
	"github.com/stretchr/testify/require"
)

type slhDSAPrecompile = SchemePrecompile[
	slhDSA,
	*slhdsa.PublicKey,
	*slhdsa.Message,
	[]byte, // context
	slhdsaParams,
]

func TestSLHDSAHappyPath(t *testing.T) {
	rng := rand.NewChaCha8([32]byte{})
	id := slhdsa.SHA2_128f
	pk, sk, err := slhdsa.GenerateKey(rng, id)
	require.NoErrorf(t, err, "slhdsa.GenerateKey(%T, %s)", rng, id.String())

	msg := []byte("hello")
	context := []byte("world")

	sig, err := slhdsa.SignDeterministic(&sk, slhdsa.NewMessage(msg), context)
	require.NoError(t, err, "slhdsa.SignDeterministic(...)")
	calldata, err := input[slhDSA](&pk, sig, context, msg)
	require.NoError(t, err, "input(...)")

	var sut slhDSAPrecompile
	got, err := sut.Run(calldata)
	mldsatest.RequirePrecompileAcceptSig(t, got, err, "%T.Run(%#x)", sut, calldata)
}
