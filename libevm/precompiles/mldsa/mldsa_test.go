package mldsa_test

import (
	"bytes"
	"crypto/mldsa"
	"slices"
	"testing"

	"github.com/arr4n/shed/testerr"
	"github.com/ava-labs/libevm/accounts/abi"
	"github.com/ava-labs/libevm/common"
	"github.com/ava-labs/libevm/core/vm"
	"github.com/ava-labs/libevm/libevm"
	"github.com/ava-labs/libevm/libevm/ethtest"
	"github.com/ava-labs/libevm/libevm/hookstest"
	"github.com/holiman/uint256"
	"github.com/stretchr/testify/require"
	"pgregory.net/rapid"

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

	eoa := common.Address{'e', 'o', 'a'}
	sdb, evm := ethtest.NewZeroEVM(t)
	sdb.SetBalance(eoa, new(uint256.Int).SetAllOne())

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

		msg := genMsg.Draw(t, "message")
		opts := genOpts.Draw(t, "SignerOpts")
		var context string
		if opts != nil {
			context = opts.Context
		}

		sig, err := sk.SignDeterministic(msg, opts)
		require.NoErrorf(t, err, "%T.SignDeterministic(%#x, %v {context = %q})", sk, msg, opts, context)

		stored := rapid.Bool().Draw(t, "store public key")
		if stored {
			for _, want := range []testerr.Want{nil, testerr.Equals(vm.ErrContractAddressCollision)} {
				_, _, err := evm.Call(vm.AccountRef(eoa), precompile, calldata(t, StorePublicKey, pub), 1e6, uint256.NewInt(0))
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

		var want testerr.Want
		switch {
		case rapid.Bool().Draw(t, "swap parameters"):
			params = drawDifferent(t, genParams, params, "incorrect ML-DSA parameters")
			want = testerr.As[WrongSignatureLen](nil)

		case rapid.Bool().Draw(t, "swap message"):
			msg = genDiffBytes(msg).Draw(t, "incorrect message")
			want = testerr.As[VerificationFailed](nil)

		case rapid.Bool().Draw(t, "tamper signature"):
			i := rapid.IntRange(0, len(sig)-1).Draw(t, "tampered byte index")
			mask := drawDifferent(t, rapid.Byte(), 0, "tampered-byte mask")
			sig[i] ^= mask
			want = testerr.As[VerificationFailed](nil)

		case rapid.Bool().Draw(t, "signature of wrong length"):
			gen := rapid.SliceOf(rapid.Byte()).Filter(func(b []byte) bool {
				return len(b) != params.SignatureSize()
			})
			sig = gen.Draw(t, "wrong-length signature")
			want = testerr.As[WrongSignatureLen](nil)

		case stored && rapid.Bool().Draw(t, "swap pubkey address"):
			old := PublicKeyAddress(pub)
			const n = common.AddressLength
			gen := rapid.SliceOfN(rapid.Byte(), n, n).Filter(func(b []byte) bool {
				return !bytes.Equal(b, old.Bytes())
			})
			pubKeyArg = common.BytesToAddress(gen.Draw(t, "address with no public key"))
			want = testerr.As[InvalidPubKey](nil)

		case !stored && rapid.Bool().Draw(t, "invalid public key bytes"):
			gen := rapid.SliceOf(rapid.Byte()).Filter(func(b []byte) bool {
				return len(b) != params.PublicKeySize()
			})
			pubKeyArg = gen.Draw(t, "public key of wrong length")
			want = testerr.As[InvalidPubKey](nil)

		case rapid.Bool().Draw(t, "swap context"):
			context = drawDifferent(t, rapid.String(), context, "incorrect context")
			want = testerr.As[VerificationFailed](nil)
		}

		cd := calldata(t, methods[params][stored], pubKeyArg, sig, msg, context)
		_, _, err = evm.StaticCall(vm.AccountRef(eoa), precompile, cd, 1e6)
		if diff := testerr.Diff(err, want); diff != "" {
			t.Error(diff)
		}
		if err != nil {
			// Avoid unreported coverage
			_ = err.Error()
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
