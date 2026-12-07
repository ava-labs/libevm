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

// Package mldsatest provides test helpers for ML-DSA packages.
package mldsatest

import (
	"crypto/mldsa"
	"testing"

	"github.com/stretchr/testify/require"
	"pgregory.net/rapid"

	"github.com/ava-labs/libevm/x/mldsaevm"
)

// maxContextLength is the maximum length of an ML-DSA context string, as
// defined by FIPS 204.
const maxContextLength = 255

// Parameters returns all ML-DSA parameter sets.
func Parameters() []mldsa.Parameters {
	return []mldsa.Parameters{mldsa.MLDSA44(), mldsa.MLDSA65(), mldsa.MLDSA87()}
}

// GenParameters generates ML-DSA parameter sets.
var GenParameters = rapid.SampledFrom(Parameters())

// Signed is a valid signature with its key, context, and message.
type Signed struct {
	SK      *mldsa.PrivateKey
	Sig     []byte
	Context string
	Msg     []byte
}

// Params returns the parameters of the signing key.
func (s Signed) Params() mldsa.Parameters {
	return s.SK.PublicKey().Parameters()
}

// DrawSigned draws a key and signs a message drawn from genMsg.
func DrawSigned(t *rapid.T, genMsg *rapid.Generator[[]byte]) Signed {
	params := GenParameters.Draw(t, "parameters")
	// Fuzzing requires determinism for reproducible coverage.
	seed := rapid.SliceOfN(rapid.Byte(), mldsa.PrivateKeySize, mldsa.PrivateKeySize).Draw(t, "seed")
	sk, err := mldsa.NewPrivateKey(params, seed)
	require.NoError(t, err, "NewPrivateKey()")

	s := Signed{
		SK:      sk,
		Context: rapid.StringN(0, maxContextLength, maxContextLength).Draw(t, "context"),
		Msg:     genMsg.Draw(t, "message"),
	}
	s.Sig, err = sk.SignDeterministic(s.Msg, &mldsa.Options{Context: s.Context})
	require.NoError(t, err, "SignDeterministic()")
	return s
}

// NotEqual draws from gen, excluding not.
func NotEqual[T comparable](t *rapid.T, gen *rapid.Generator[T], not T, label string) T {
	return gen.Filter(func(x T) bool { return x != not }).Draw(t, label)
}

// PrecompileSelector returns the byte that selects the parameters in
// precompile input, derived from [mldsaevm.Input].
func PrecompileSelector(t require.TestingT, params mldsa.Parameters) byte {
	sk, err := mldsa.NewPrivateKey(params, make([]byte, mldsa.PrivateKeySize))
	require.NoError(t, err, "NewPrivateKey()")
	in, err := mldsaevm.Input(sk.PublicKey(), make([]byte, params.SignatureSize()), "", nil)
	require.NoError(t, err, "Input()")
	return in[0]
}

// MustKey generates a random key with the parameters.
func MustKey(t *testing.T, params mldsa.Parameters) *mldsa.PrivateKey {
	t.Helper()
	sk, err := mldsa.GenerateKey(params)
	require.NoError(t, err)
	return sk
}
