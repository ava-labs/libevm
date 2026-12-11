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

package mldsatest

import (
	"crypto/mldsa"
	"testing"

	"github.com/ava-labs/libevm/x/mldsaevm/internal/paramset"
	"github.com/stretchr/testify/require"
	"pgregory.net/rapid"
)

func TestForgeZeroT1(t *testing.T) {
	for _, p := range paramset.All() {
		t.Run(p.String(), func(t *testing.T) {
			rapid.Check(t, propForgeZeroT1(p))
		})
	}
}

func propForgeZeroT1(p mldsa.Parameters) func(*rapid.T) {
	return func(t *rapid.T) {
		rho := GenHash.Draw(t, "rho")
		pk, err := ZeroT1PublicKey(p, rho)
		require.NoErrorf(t, err, "ZeroT1PublicKey(%#x)", rho)

		context := GenContext.Draw(t, "context")
		msg := rapid.SliceOf(rapid.Byte()).Draw(t, "message")

		sig, err := ForgeZeroT1Sig(pk, context, msg)
		require.NoError(t, err, "ForgeZeroT1Sig(...)")
		require.NoErrorf(t, mldsa.Verify(pk, msg, sig, &mldsa.Options{Context: context}), "mldsa.Verify(ForgeZeroT1Sig())")
	}
}
