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

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"pgregory.net/rapid"

	"github.com/ava-labs/libevm/x/evmpqsig/internal/mldsautils"
)

func TestForgeZeroT1(t *testing.T) {
	t.Parallel()
	rapid.Check(t, propForgeZeroT1())
}

func FuzzForgeZeroT1(f *testing.F) {
	f.Fuzz(rapid.MakeFuzz(propForgeZeroT1()))
}

func propForgeZeroT1() func(*rapid.T) {
	return func(t *rapid.T) {
		p := GenParameters.Draw(t, "parameter set")

		rho := GenHash.Draw(t, "rho")
		pk, err := ZeroT1PublicKey(p, rho)
		require.NoErrorf(t, err, "ZeroT1PublicKey(%#x)", rho)

		assert.Truef(t, mldsautils.ZeroPublicKey(pk), "mldsautils.ZeroPublicKey(ZeroT1PublicKey(%s, %#x))", p, rho)

		context := GenContext.Draw(t, "context")
		msg := rapid.SliceOf(rapid.Byte()).Draw(t, "message")

		sig, err := ForgeZeroT1Sig(pk, context, msg)
		require.NoError(t, err, "ForgeZeroT1Sig(...)")
		require.NoErrorf(t, mldsa.Verify(pk, msg, sig, &mldsa.Options{Context: context}), "mldsa.Verify(ForgeZeroT1Sig(...))")
	}
}
