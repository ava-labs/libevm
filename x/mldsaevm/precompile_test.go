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
	"crypto/mldsa"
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

		got, err := Precompile{}.Run(input)
		mldsatest.RequirePrecompileAcceptSig(t, got, err, "%T.Run(<valid input>)", Precompile{})

		baseGas := map[string]uint64{
			"ML-DSA-44": 6_000,
			"ML-DSA-65": 8_000,
			"ML-DSA-87": 13_000,
		}[s.Params().String()]
		msgWords := uint64((len(s.Msg) + 31) / 32)
		require.Equalf(t, baseGas+6*msgWords, Precompile{}.RequiredGas(input), "%T.RequiredGas(<valid input with %d-byte message>)", Precompile{}, len(s.Msg))

		offsets := struct{ pub, c, context, sig, msg int }{
			pub: 1,
			c:   1 + s.Params().PublicKeySize(),
		}
		offsets.context = offsets.c + 1
		offsets.sig = offsets.context + len(s.Context)
		offsets.msg = offsets.sig + s.Params().SignatureSize()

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
				mldsatest.TamperWith(t, bad[offsets.sig:offsets.msg], "signature")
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
			"zero-t1 public key": func() {
				rho := mldsatest.GenHash.Draw(t, "rho")
				pk, err := mldsatest.ZeroT1PublicKey(s.Params(), rho)
				require.NoErrorf(t, err, "mldsatest.ZeroT1PublicKey(%q, %#x)", s.Params(), rho)
				copy(bad[offsets.pub:], pk.Bytes())

				sig, err := mldsatest.ForgeZeroT1Sig(pk, s.Context, s.Msg)
				require.NoError(t, err, "mldsatest.ForgeZeroT1Sig(...)")
				copy(bad[offsets.sig:], sig)

				// Without the precompile's own check, the forgery would be valid.
				require.NoErrorf(
					t, mldsa.Verify(pk, s.Msg, sig, &mldsa.Options{Context: s.Context}),
					"mldsa.Verify(<degenerate public key>, <forged signature over same contents>)",
				)
			},
		}
		if len(s.Context) > 0 {
			corruptions["tampered context"] = func() {
				mldsatest.TamperWith(t, bad[offsets.context:offsets.sig], "context")
			}
		}
		if len(s.Msg) > 0 {
			corruptions["tampered message"] = func() {
				mldsatest.TamperWith(t, bad[offsets.msg:], "message")
			}
		}

		unhappy := mldsatest.DrawAndCall(t, corruptions, "unhappy path")
		got, err = Precompile{}.Run(bad)
		mldsatest.RequirePrecompileRejectSig(t, got, err, "%T.Run(<%s>)", Precompile{}, unhappy)
		_ = Precompile{}.RequiredGas(bad) // MUST NOT panic
	}
}

func TestRequiredGasWithoutParameters(t *testing.T) {
	for _, input := range [][]byte{nil, {0}, {45}} {
		require.Equalf(t, uint64(6_000), Precompile{}.RequiredGas(input), "%T.RequiredGas(%#x)", Precompile{}, input)
	}
}

func TestDegeneratePublicKey(t *testing.T) {
	rapid.Check(t, propDegeneratePublicKey(t))
}

func FuzzDegeneratePublicKey(f *testing.F) {
	f.Fuzz(rapid.MakeFuzz(propDegeneratePublicKey(f)))
}

func propDegeneratePublicKey(tb testing.TB) func(*rapid.T) {
	return func(t *rapid.T) {
		params := mldsatest.GenParameters.Draw(t, "parameter set")
		rho := mldsatest.GenHash.Draw(t, "rho")
		pk, err := mldsatest.ZeroT1PublicKey(params, rho)
		require.NoErrorf(t, err, "mldsatest.ZeroT1PublicKey(%q, %#x)", params.String(), rho)
		require.True(t, DegeneratePublicKey(pk), "DegeneratePublicKey(<degenerate>)")

		sk, err := mldsa.NewPrivateKey(params, mldsatest.GenPrivateKeySeed.Draw(t, "seed for valid private key"))
		require.NoErrorf(t, err, "mldsa.NewPrivateKey(%q)", params.String())
		require.False(t, DegeneratePublicKey(sk.PublicKey()), "DegeneratePublicKey(<valid>)")
	}
}
