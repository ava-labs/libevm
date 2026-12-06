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
	stdmldsa "crypto/mldsa"
	"testing"

	"github.com/stretchr/testify/require"
	"pgregory.net/rapid"

	"github.com/ava-labs/libevm/x/mldsa"
)

// GenVariant generates supported variants.
var GenVariant = rapid.SampledFrom(mldsa.Variants())

// Signed is a valid signature with its key, context, and message.
type Signed struct {
	V       mldsa.Variant
	SK      *stdmldsa.PrivateKey
	PK      *stdmldsa.PublicKey
	Sig     []byte
	Context string
	Msg     []byte
}

// DrawSigned draws a key and signs a message drawn from genMsg.
func DrawSigned(t *rapid.T, genMsg *rapid.Generator[[]byte]) Signed {
	v := GenVariant.Draw(t, "variant")
	// Fuzzing requires determinism for reproducible coverage.
	seed := rapid.SliceOfN(rapid.Byte(), stdmldsa.PrivateKeySize, stdmldsa.PrivateKeySize).Draw(t, "seed")
	sk, err := stdmldsa.NewPrivateKey(v.Parameters(), seed)
	require.NoError(t, err, "NewPrivateKey()")

	s := Signed{
		V:       v,
		SK:      sk,
		PK:      sk.PublicKey(),
		Context: rapid.StringN(0, mldsa.MaxContextLength, mldsa.MaxContextLength).Draw(t, "context"),
		Msg:     genMsg.Draw(t, "message"),
	}
	s.Sig, err = sk.SignDeterministic(s.Msg, &stdmldsa.Options{Context: s.Context})
	require.NoError(t, err, "SignDeterministic()")
	return s
}

// NotEqual draws from gen, excluding not.
func NotEqual[T comparable](t *rapid.T, gen *rapid.Generator[T], not T, label string) T {
	return gen.Filter(func(x T) bool { return x != not }).Draw(t, label)
}

// MustKey generates a random key of the variant.
func MustKey(t *testing.T, v mldsa.Variant) *stdmldsa.PrivateKey {
	t.Helper()
	sk, err := stdmldsa.GenerateKey(v.Parameters())
	require.NoError(t, err)
	return sk
}
