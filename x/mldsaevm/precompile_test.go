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
	"github.com/ava-labs/libevm/x/mldsaevm/internal/paramset"

	. "github.com/ava-labs/libevm/x/mldsaevm"
)

func TestPrecompile(t *testing.T) {
	rapid.Check(t, precompileProp(t))
}

func FuzzPrecompile(f *testing.F) {
	f.Fuzz(rapid.MakeFuzz(precompileProp(f)))
}

func precompileProp(testing.TB) func(*rapid.T) {
	return func(t *rapid.T) {
		s := mldsatest.DrawSigned(t, rapid.SliceOf(rapid.Byte()))

		input, err := Input(s.SK.PublicKey(), s.Sig, s.Context, s.Msg)
		require.NoErrorf(t, err, "Input(%s public key, ...)", s.Params())

		valid := []byte{31: 1}
		got, err := Precompile{}.Run(input)
		require.NoErrorf(t, err, "%T.Run(<valid input>)", Precompile{})
		require.Equalf(t, valid, got, "%T.Run(<valid input>)", Precompile{})

		offsets := struct{ pub, sig, c, context, msg int }{
			pub: 1,
			sig: 1 + s.Params().PublicKeySize(),
			c:   1 + s.Params().PublicKeySize() + s.Params().SignatureSize(),
		}
		offsets.context = offsets.c + 1
		offsets.msg = offsets.context + len(s.Context)

		bad := slices.Clone(input)
		corruptions := map[string]func(){
			"empty input": func() {
				bad = nil
			},
			"wrong parameters": func() {
				other := mldsatest.NotEqual(t, mldsatest.GenParameters, s.Params(), "wrong parameters")
				bad[0], _ = paramset.Selector(other)
			},
			"invalid selector": func() {
				bad[0] = mldsatest.NotEqual(t, rapid.Byte(), input[0], "invalid selector")
			},
			"tampered signature": func() {
				i := rapid.IntRange(offsets.sig, offsets.c-1).Draw(t, "tampered signature byte")
				bad[i] ^= mldsatest.NotEqual(t, rapid.Byte(), 0, "mask")
			},
			"truncated": func() {
				// Truncate within the header; any longer prefix leaves
				// well-formed input with a shorter message, which is the
				// original (valid) input when the message is empty.
				bad = bad[:rapid.IntRange(0, offsets.msg-1).Draw(t, "truncate")]
			},
			"wrong context length": func() {
				c := mldsatest.NotEqual(t, rapid.Byte(), byte(len(s.Context)), "wrong context length")
				bad[offsets.c] = c
			},
			"message suffix": func() {
				extra := rapid.SliceOfN(rapid.Byte(), 1, -1).Draw(t, "message suffix")
				bad = append(bad, extra...)
			},
		}
		if len(s.Context) > 0 {
			corruptions["tampered context"] = func() {
				i := rapid.IntRange(offsets.context, offsets.msg-1).Draw(t, "tampered context byte")
				bad[i] ^= mldsatest.NotEqual(t, rapid.Byte(), 0, "mask")
			}
		}
		if len(s.Msg) > 0 {
			corruptions["tampered message"] = func() {
				i := rapid.IntRange(offsets.msg, len(input)-1).Draw(t, "tampered message byte")
				bad[i] ^= mldsatest.NotEqual(t, rapid.Byte(), 0, "mask")
			}
		}

		unhappy := mldsatest.DrawAndCall(t, corruptions, "unhappy path")
		got, err = Precompile{}.Run(bad)
		require.NoErrorf(t, err, "%T.Run(<%s>)", Precompile{}, unhappy)
		require.Emptyf(t, got, "%T.Run(<%s>)", Precompile{}, unhappy)
	}
}
