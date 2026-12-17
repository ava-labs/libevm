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

package evmpqsig_test

import (
	"crypto/mldsa"
	"slices"
	"testing"

	"github.com/ethereum/go-ethereum/common"
	"github.com/holiman/uint256"
	"github.com/stretchr/testify/require"
	"pgregory.net/rapid"

	"github.com/ava-labs/libevm/x/evmpqsig/internal/mldsatest"
	"github.com/ava-labs/libevm/x/evmpqsig/internal/paramset"

	. "github.com/ava-labs/libevm/x/evmpqsig"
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

		input, err := Input[MLDSA](s.SK.PublicKey(), s.Sig, s.Context, s.Msg)
		require.NoErrorf(t, err, "Input(%s public key, ...)", s.Params())

		got, err := MLDSAPrecompile{}.Run(input)
		mldsatest.RequirePrecompileAcceptSig(t, got, err, "%T.Run(<valid input>)", MLDSAPrecompile{})

		baseGas := map[string]uint64{
			"ML-DSA-44": 6_000,
			"ML-DSA-65": 8_000,
			"ML-DSA-87": 13_000,
		}[s.Params().String()]
		msgWords := uint64((len(s.Msg) + 31) / 32)
		require.Equalf(t, baseGas+6*msgWords, MLDSAPrecompile{}.RequiredGas(input), "%T.RequiredGas(<valid input with %d-byte message>)", MLDSAPrecompile{}, len(s.Msg))

		offsets := struct{ pub, c, context, sigLen, sig, msg int }{
			pub: 1,
			c:   1 + s.Params().PublicKeySize(),
		}
		offsets.context = offsets.c + 32
		offsets.sigLen = offsets.context + len(s.Context)
		offsets.sig = offsets.sigLen + 32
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
				w := drawWrongLengthWord(t, len(s.Context), "wrong context length")
				copy(bad[offsets.c:], w[:])
			},
			"wrong signature length": func() {
				w := drawWrongLengthWord(t, s.Params().SignatureSize(), "wrong signature length")
				copy(bad[offsets.sigLen:], w[:])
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
					"mldsa.Verify(<zero public key>, <forged signature over same contents>)",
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
		got, err = MLDSAPrecompile{}.Run(bad)
		mldsatest.RequirePrecompileRejectSig(t, got, err, "%T.Run(<%s>)", MLDSAPrecompile{}, unhappy)
		_ = MLDSAPrecompile{}.RequiredGas(bad) // MUST NOT panic
	}
}

// drawWrongLengthWord draws a 32-byte length word that isn't equal to n, either
// a small value or an arbitrary word.
func drawWrongLengthWord(t *rapid.T, n int, label string) common.Hash {
	small := rapid.Map(rapid.IntRange(0, 1<<16), func(x int) common.Hash {
		return uint256.NewInt(uint64(x)).Bytes32()
	})
	gen := rapid.OneOf(small, mldsatest.GenHash)
	return mldsatest.NotEqual(t, gen, common.Hash(uint256.NewInt(uint64(n)).Bytes32()), label)
}

func TestRequiredGasWithoutParameters(t *testing.T) {
	for _, input := range [][]byte{nil, {0}, {45}} {
		require.Equalf(t, uint64(6_000), MLDSAPrecompile{}.RequiredGas(input), "%T.RequiredGas(%#x)", MLDSAPrecompile{}, input)
	}
}
