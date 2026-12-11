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

	"github.com/ava-labs/libevm/x/mldsaevm/weak"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"pgregory.net/rapid"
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

		assert.True(t, weak.PublicKey(pk), "weak.PublicKey(ZeroT1PublicKey())")

		context := GenContext.Draw(t, "context")
		msg := rapid.SliceOf(rapid.Byte()).Draw(t, "message")

		sig, err := ForgeZeroT1Sig(pk, context, msg)
		require.NoError(t, err, "ForgeZeroT1Sig(...)")
		require.NoErrorf(t, mldsa.Verify(pk, msg, sig, &mldsa.Options{Context: context}), "mldsa.Verify(ForgeZeroT1Sig(...))")
	}
}

func TestForgeWeakT1(t *testing.T) {
	t.Parallel()
	rapid.Check(t, propForgeWeakT1())
}

func FuzzForgeWeakT1(f *testing.F) {
	f.Fuzz(rapid.MakeFuzz(propForgeWeakT1()))
}

func propForgeWeakT1() func(*rapid.T) {
	return func(t *rapid.T) {
		p := GenParameters.Draw(t, "parameter set")

		rho := GenHash.Draw(t, "rho")
		mask := rapid.SliceOfN(rapid.Byte(), 0, p.PublicKeySize()-32).Draw(t, "mask")
		pk, err := WeakT1PublicKey(p, rho, mask)
		require.NoErrorf(t, err, "WeakT1PublicKey(%#x, %#x)", rho, mask)

		assert.True(t, weak.PublicKey(pk), "weak.PublicKey(WeakT1PublicKey())")

		context := GenContext.Draw(t, "context")
		msg := rapid.SliceOf(rapid.Byte()).Draw(t, "message")

		sig, err := ForgeWeakT1Sig(pk, context, msg)
		require.NoError(t, err, "ForgeWeakT1Sig(...)")
		require.NoErrorf(t, mldsa.Verify(pk, msg, sig, &mldsa.Options{Context: context}), "mldsa.Verify(ForgeWeakT1Sig(...))")
	}
}
