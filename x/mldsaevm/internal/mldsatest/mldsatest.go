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
	"bytes"
	"crypto/mldsa"
	"fmt"
	"maps"
	"slices"

	"github.com/stretchr/testify/require"
	"pgregory.net/rapid"

	"github.com/ava-labs/libevm/x/mldsaevm/internal/paramset"
)

// maxContextLength is the maximum length of an ML-DSA context string, as
// defined by FIPS 204.
const maxContextLength = 255

// GenParameters generates supported ML-DSA parameter sets.
var GenParameters = rapid.SampledFrom(paramset.All())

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
	require.NoErrorf(t, err, "mldsa.NewPrivateKey(%s, ...)", params)

	s := Signed{
		SK:      sk,
		Context: rapid.StringN(0, maxContextLength, maxContextLength).Draw(t, "context"),
		Msg:     genMsg.Draw(t, "message"),
	}
	s.Sig, err = sk.SignDeterministic(s.Msg, &mldsa.Options{Context: s.Context})
	require.NoErrorf(t, err, "%T.SignDeterministic(...)", sk)
	return s
}

// NotEqual draws from gen, excluding not.
func NotEqual[T comparable](t *rapid.T, gen *rapid.Generator[T], not T, label string) T {
	return gen.Filter(func(x T) bool { return x != not }).Draw(t, label)
}

// MustKey generates a random key with the parameters.
func MustKey(t interface {
	require.TestingT
	Helper()
}, params mldsa.Parameters) *mldsa.PrivateKey {
	t.Helper()
	sk, err := mldsa.GenerateKey(params)
	require.NoErrorf(t, err, "mldsa.GenerateKey(%s)", params)
	return sk
}

// DrawAndCall draws a key from fns, calls the respective function, and returns
// the key.
func DrawAndCall(t *rapid.T, fns map[string]func(), label string) string {
	// Sorted for determinism, as required for reproducible fuzzing.
	name := rapid.SampledFrom(slices.Sorted(maps.Keys(fns))).Draw(t, label)
	fns[name]()
	return name
}

// A Result is the return data and error of an EVM call, contract creation, or
// precompile.
type Result struct {
	Ret []byte
	Err error
}

// RequireResult fails t unless ret and err equal want.Ret and want.Err.
//
// libevm returns revert data alongside
// [github.com/ethereum/go-ethereum/core/vm.ErrExecutionReverted], and checks
// for the error by equality, not [errors.Is], so the return data and the
// precise error MUST always be asserted together. Errors are therefore compared
// with ==, and return data with [bytes.Equal].
func RequireResult(t require.TestingT, ret []byte, err error, want Result, msgAndArgs ...any) {
	if h, ok := t.(interface{ Helper() }); ok {
		h.Helper()
	}
	if bytes.Equal(ret, want.Ret) && err == want.Err {
		return
	}
	require.Fail(t, fmt.Sprintf("got (%#x, %v); want (%#x, %v)", ret, err, want.Ret, want.Err), msgAndArgs...)
}
