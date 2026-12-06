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

package mldsa_test

import (
	"bytes"
	"slices"
	"testing"

	"filippo.io/mldsa"
	"github.com/arr4n/shed/testerr"
	"github.com/holiman/uint256"
	"github.com/stretchr/testify/require"
	"pgregory.net/rapid"

	"github.com/ava-labs/libevm/accounts/abi"
	"github.com/ava-labs/libevm/common"
	"github.com/ava-labs/libevm/core/vm"
	"github.com/ava-labs/libevm/crypto"
	"github.com/ava-labs/libevm/libevm"
	"github.com/ava-labs/libevm/libevm/ethtest"
	"github.com/ava-labs/libevm/libevm/hookstest"

	_ "embed"

	. "github.com/ava-labs/libevm/libevm/precompiles/mldsa"
)

var (
	//go:embed mldsasol/IMLDSA.abi
	abiJSON  []byte
	contract abi.ABI
)

func init() {
	var err error
	contract, err = abi.JSON(bytes.NewReader(abiJSON))
	if err != nil {
		panic(err)
	}
}

// Solidity methods are polymorphic so [abi.JSON] adds an incrementing suffix
// when it encounters the same name again. The actual strings are an internal
// implementation detail, but do correspond to the method names on the concrete
// type.
type method string

const (
	StorePublicKey      method = "StorePublicKey"
	MLDSA44             method = "MLDSA440"
	MLDSA44StoredPubKey method = "MLDSA44"
	MLDSA65             method = "MLDSA650"
	MLDSA65StoredPubKey method = "MLDSA65"
	MLDSA87             method = "MLDSA870"
	MLDSA87StoredPubKey method = "MLDSA87"
)

func calldata(t require.TestingT, name method, args ...any) []byte {
	m, ok := contract.Methods[string(name)]
	require.Truef(t, ok, "%T.Methods[%q] ok", contract, name)

	buf, err := m.Inputs.Pack(args...)
	require.NoErrorf(t, err, "%T{%q}.Inputs.Pack(%v)", m, name, args)
	return slices.Concat(m.ID, buf)
}

func TestIntegration(t *testing.T) {
	rapid.Check(t, rapidProp(t))
}
func FuzzIntegration(f *testing.F) {
	f.Fuzz(rapid.MakeFuzz(rapidProp(f)))
}

func rapidProp(t testing.TB) func(*rapid.T) {
	var precompile common.Address
	stub := hookstest.Stub{
		PrecompileOverrides: map[common.Address]libevm.PrecompiledContract{
			precompile: NewPrecompile(),
		},
	}
	stub.Register(t)

	genParams := rapid.SampledFrom([]mldsa.Parameters{
		mldsa.MLDSA44(),
		mldsa.MLDSA65(),
		mldsa.MLDSA87(),
	})
	genMsg := rapid.SliceOf(rapid.Byte())
	genOpts := rapid.Custom(func(t *rapid.T) *mldsa.Options {
		if rapid.Bool().Draw(t, "nil options") {
			return nil
		}
		return &mldsa.Options{
			Context: rapid.StringN(0, 255, 255).Draw(t, "context"),
		}
	})
	genDiffBytes := func(to []byte) *rapid.Generator[[]byte] {
		return rapid.SliceOf(rapid.Byte()).Filter(func(b []byte) bool {
			return !bytes.Equal(b, to)
		})
	}

	eoa := vm.AccountRef{'e', 'o', 'a'}
	sdb, evm := ethtest.NewZeroEVM(t)
	sdb.SetBalance(eoa.Address(), new(uint256.Int).SetAllOne())

	return func(t *rapid.T) {
		snap := sdb.Snapshot()
		t.Cleanup(func() {
			sdb.RevertToSnapshot(snap)
		})

		params := genParams.Draw(t, "primary ML-DSA parameters")
		t.Log(params.String())

		// Fuzzing requires determinism for reproducible coverage.
		seed := rapid.SliceOfN(rapid.Byte(), 32, 32).Draw(t, "private-key seed")
		sk, err := mldsa.NewPrivateKey(params, seed)
		require.NoErrorf(t, err, "mldsa.NewPrivateKey(%s, %#x)", params.String(), seed)
		pub := sk.PublicKey().Bytes()

		opts := genOpts.Draw(t, "SignerOpts")
		var context string
		if opts != nil {
			context = opts.Context
		}

		msg := genMsg.Draw(t, "message")
		hashed := rapid.Bool().Draw(t, "hash message")
		if hashed {
			msg = crypto.Keccak256(msg)
		}

		sig, err := sk.SignDeterministic(msg, opts)
		require.NoErrorf(t, err, "%T.SignDeterministic(%#x, %v {context = %q})", sk, msg, opts, context)

		stored := rapid.Bool().Draw(t, "store public key")
		if stored {
			for _, want := range []testerr.Want{nil, testerr.Equals(vm.ErrContractAddressCollision)} {
				_, _, err := evm.Call(eoa, precompile, calldata(t, StorePublicKey, pub), 1e6, uint256.NewInt(0))
				if diff := testerr.Diff(err, want); diff != "" {
					t.Fatalf("%T.Call(_, precompile, StorePublicKey(), ...) %s", evm, diff)
				}
			}
		}

		methods := map[mldsa.Parameters]map[bool]method{
			mldsa.MLDSA44(): {false: MLDSA44, true: MLDSA44StoredPubKey},
			mldsa.MLDSA65(): {false: MLDSA65, true: MLDSA65StoredPubKey},
			mldsa.MLDSA87(): {false: MLDSA87, true: MLDSA87StoredPubKey},
		}

		var pubKeyArg any = pub
		if stored {
			pubKeyArg = PublicKeyAddress(pub)
		}

		var wantErr testerr.Want
		switch rapid.IntMax(6).Draw(t, "unhappy path index") {
		case 0:
			// happy path

		case 1:
			params = drawDifferent(t, genParams, params, "incorrect ML-DSA parameters")
			wantErr = testerr.As[WrongSignatureLen](nil)

		case 2:
			msg = genDiffBytes(msg).Draw(t, "incorrect message")
			wantErr = testerr.As[VerificationFailed](nil)

		case 3:
			i := rapid.IntRange(0, len(sig)-1).Draw(t, "tampered byte index")
			mask := drawDifferent(t, rapid.Byte(), 0, "tampered-byte mask")
			sig[i] ^= mask
			wantErr = testerr.As[VerificationFailed](nil)

		case 4:
			gen := rapid.SliceOf(rapid.Byte()).Filter(func(b []byte) bool {
				return len(b) != params.SignatureSize()
			})
			sig = gen.Draw(t, "wrong-length signature")
			wantErr = testerr.As[WrongSignatureLen](nil)

		case 5:
			if stored {
				old := PublicKeyAddress(pub)
				const n = common.AddressLength
				gen := rapid.SliceOfN(rapid.Byte(), n, n).Filter(func(b []byte) bool {
					return !bytes.Equal(b, old.Bytes())
				})
				pubKeyArg = common.BytesToAddress(gen.Draw(t, "address with no public key"))
				wantErr = testerr.As[InvalidPubKey](nil)
			} else {
				gen := rapid.SliceOf(rapid.Byte()).Filter(func(b []byte) bool {
					return len(b) != params.PublicKeySize()
				})
				pubKeyArg = gen.Draw(t, "public key of wrong length")
				wantErr = testerr.As[InvalidPubKey](nil)
			}

		case 6:
			context = drawDifferent(t, rapid.String(), context, "incorrect context")
			wantErr = testerr.As[VerificationFailed](nil)
		}

		input := calldata(t, methods[params][stored], pubKeyArg, sig, msg, context)
		switch rapid.IntMax(2).Draw(t, "corrupt calldata") {
		case 0:
			// happy path

		case 1:
			input = input[:rapid.IntRange(0, abi.SelectorByteLen-1).Draw(t, "selector truncation")]
			wantErr = testerr.Equals(vm.ErrExecutionReverted)

		case 2:
			// The ABI decoder doesn't require the final argument's padding, so
			// the truncation MUST remove at least one non-padding byte. This
			// assumes `context` is the last argument.
			padding := (32 - len(context)%32) % 32
			n := rapid.IntRange(abi.SelectorByteLen, len(input)-padding-1).Draw(t, "calldata truncation")
			input = input[:n]
			wantErr = testerr.Contains("abi:")
		}

		want := []byte{31: 1}
		if wantErr != nil {
			want = nil
		}
		got, _, err := evm.StaticCall(eoa, precompile, input, 1e6)
		if diff := testerr.Diff(err, wantErr); diff != "" {
			t.Fatal(diff)
		}
		if !bytes.Equal(got, want[:]) {
			t.Errorf("got %#x; want %#x", got, want)
		}
		if err != nil {
			// Avoid unreported coverage
			_ = err.Error()
		}

		if !hashed || wantErr != nil {
			return
		}

		data, err := BuildERC1271(sk.PublicKey(), sig, context, stored)
		require.NoError(t, err, "BuildERC1271(...)")
		input = calldata(t, "isValidSignature", common.BytesToHash(msg), data)

		want = make([]byte, 32)
		copy(want[:4], crypto.Keccak256([]byte("isValidSignature(bytes32,bytes)")))

		if got, _, err := evm.StaticCall(eoa, precompile, input, 1e6); err != nil || !bytes.Equal(got, want) {
			t.Errorf("got (%#x, %v); want (%#x, nil)", got, err, want)
		}
	}
}

func generateDifferent[T comparable](gen *rapid.Generator[T], to T) *rapid.Generator[T] {
	return gen.Filter(func(x T) bool {
		return x != to
	})
}

func drawDifferent[T comparable](t *rapid.T, gen *rapid.Generator[T], to T, label string) T {
	return generateDifferent(gen, to).Draw(t, label)
}
