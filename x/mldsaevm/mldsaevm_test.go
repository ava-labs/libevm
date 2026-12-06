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

package mldsaevm_test

import (
	"slices"
	"testing"

	"github.com/stretchr/testify/require"
	"pgregory.net/rapid"

	"github.com/ava-labs/libevm/x/mldsaevm/internal/mldsatest"

	. "github.com/ava-labs/libevm/x/mldsaevm"
)

func TestVariantConstants(t *testing.T) {
	for _, v := range Variants() {
		p := v.Parameters()
		require.Equalf(t, p.PublicKeySize(), v.PublicKeySize(), "%s public-key size", v)
		require.Equalf(t, p.SignatureSize(), v.SignatureSize(), "%s signature size", v)
		got, ok := VariantOf(p)
		require.Truef(t, ok, "VariantOf(%s)", p)
		require.Equal(t, v, got, "VariantOf(%s)", p)
	}
}

func TestPrecompile(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		s := mldsatest.DrawSigned(t, rapid.SliceOf(rapid.Byte()))

		input, err := PrecompileInput(s.PK, s.Sig, s.Context, s.Msg)
		require.NoError(t, err, "PrecompileInput()")

		valid := make([]byte, 32)
		valid[31] = 1
		got, err := Precompile{}.Run(input)
		require.NoError(t, err)
		require.Equal(t, valid, got, "Run() with valid signature")

		offsets := struct{ pub, sig, c, context, msg int }{
			pub: 1,
			sig: 1 + s.V.PublicKeySize(),
			c:   1 + s.V.PublicKeySize() + s.V.SignatureSize(),
		}
		offsets.context = offsets.c + 1
		offsets.msg = offsets.context + len(s.Context)

		bad := slices.Clone(input)
		switch rapid.IntRange(0, 5).Draw(t, "unhappy path") {
		case 0:
			bad[0] = byte(mldsatest.NotEqual(t, mldsatest.GenVariant, s.V, "wrong variant"))
		case 1:
			bad[0] = mldsatest.NotEqual(t, rapid.Byte(), byte(s.V), "invalid variant")
		case 2:
			i := rapid.IntRange(offsets.sig, offsets.c-1).Draw(t, "tampered signature byte")
			bad[i] ^= mldsatest.NotEqual(t, rapid.Byte(), 0, "mask")
		case 3:
			// Excludes the last byte of the message as that may be a valid
			// truncation of an empty message.
			bad = bad[:rapid.IntRange(0, offsets.msg-1).Draw(t, "truncate")]
		case 4:
			c := mldsatest.NotEqual(t, rapid.Byte(), byte(len(s.Context)), "wrong context length")
			bad[offsets.c] = c
		case 5:
			extra := rapid.SliceOfN(rapid.Byte(), 1, -1).Draw(t, "message suffix")
			bad = append(bad, extra...)
		}
		got, err = Precompile{}.Run(bad)
		require.NoError(t, err)
		require.Empty(t, got, "Run() with invalid input")
	})
}
