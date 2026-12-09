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

	"github.com/ethereum/go-ethereum/core/vm"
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

type tHelper interface{ Helper() }

func helper(t require.TestingT) (h tHelper, ok bool) {
	h, ok = t.(tHelper)
	return
}

// MagicWord is neither please nor abracadabra; it is the ERC-1271 magic value,
// 0x1626ba7e, as a left-aligned word.
func MagicWord() []byte {
	return []byte{
		0x16, 0x26, 0xba, 0x7e,
		31: 0,
	}
}

func requireResult(t require.TestingT, got, want []byte, gotErr, wantErr error, msg string, args ...any) {
	if t, ok := helper(t); ok {
		t.Helper()
	}
	// [vm.EVMInterpreter.Run] returns / expects exact error equality.
	if !bytes.Equal(got, want) || gotErr != wantErr {
		t.Errorf("%s got (%#x, %v); want (%#x, %v)", fmt.Sprintf(msg, args...), got, gotErr, want, wantErr)
		t.FailNow()
	}
}

// RequirePrecompileAcceptSig fails t unless got and err are the result of the
// precompile accepting a signature: the 32-byte word 1 and a nil error.
func RequirePrecompileAcceptSig(t require.TestingT, got []byte, err error, msg string, args ...any) {
	if t, ok := helper(t); ok {
		t.Helper()
	}
	requireResult(t, got, []byte{31: 1}, err, nil, msg, args...)
}

// RequireQeyAcceptSig fails t unless got and err are the result of a Qey
// accepting a signature: [MagicWord] and a nil error.
func RequireQeyAcceptSig(t require.TestingT, got []byte, err error, msg string, args ...any) {
	if t, ok := helper(t); ok {
		t.Helper()
	}
	requireResult(t, got, MagicWord(), err, nil, msg, args...)
}

// RequirePrecompileRejectSig fails t unless got and err are the result of the
// precompile rejecting a signature: empty output and a nil error.
func RequirePrecompileRejectSig(t require.TestingT, got []byte, err error, msg string, args ...any) {
	if t, ok := helper(t); ok {
		t.Helper()
	}
	requireResult(t, got, nil, err, nil, msg, args...)
}

// RequireQeyRejectSig fails t unless got and err are the result of a Qey
// rejecting a signature: a zero word and a nil error.
func RequireQeyRejectSig(t require.TestingT, got []byte, err error, msg string, args ...any) {
	if t, ok := helper(t); ok {
		t.Helper()
	}
	requireResult(t, got, make([]byte, 32), err, nil, msg, args...)
}

// RequireRevertEmpty fails t unless got and err are the result of a revert
// without data: empty output and exactly [vm.ErrExecutionReverted].
func RequireRevertEmpty(t require.TestingT, got []byte, err error, msg string, args ...any) {
	if t, ok := helper(t); ok {
		t.Helper()
	}
	requireResult(t, got, nil, err, vm.ErrExecutionReverted, msg, args...)
}
