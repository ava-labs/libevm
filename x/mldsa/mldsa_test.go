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
	"crypto/mldsa"
	"slices"
	"testing"

	"github.com/ethereum/go-ethereum/accounts/abi"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/rawdb"
	"github.com/ethereum/go-ethereum/core/state"
	"github.com/ethereum/go-ethereum/core/vm"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/params"
	"github.com/holiman/uint256"
	"github.com/stretchr/testify/require"
	"pgregory.net/rapid"

	. "github.com/ava-labs/libevm/x/mldsa"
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
	require.Equal(t, crypto.Keccak256([]byte(IsValidSignatureSig))[:4], ERC1271MagicValue[:])
}

var genVariant = rapid.SampledFrom(Variants())

type signed struct {
	v       Variant
	sk      *mldsa.PrivateKey
	pk      *mldsa.PublicKey
	sig     []byte
	context string
	msg     []byte
}

func drawSigned(t *rapid.T, genMsg *rapid.Generator[[]byte]) signed {
	v := genVariant.Draw(t, "variant")
	// Fuzzing requires determinism for reproducible coverage.
	seed := rapid.SliceOfN(rapid.Byte(), mldsa.PrivateKeySize, mldsa.PrivateKeySize).Draw(t, "seed")
	sk, err := mldsa.NewPrivateKey(v.Parameters(), seed)
	require.NoError(t, err, "mldsa.NewPrivateKey()")

	s := signed{
		v:       v,
		sk:      sk,
		pk:      sk.PublicKey(),
		context: rapid.StringN(0, MaxContextLength, MaxContextLength).Draw(t, "context"),
		msg:     genMsg.Draw(t, "message"),
	}
	s.sig, err = sk.SignDeterministic(s.msg, &mldsa.Options{Context: s.context})
	require.NoError(t, err, "SignDeterministic()")
	return s
}

func notEqual[T comparable](t *rapid.T, gen *rapid.Generator[T], not T, label string) T {
	return gen.Filter(func(x T) bool { return x != not }).Draw(t, label)
}

func TestPrecompile(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		s := drawSigned(t, rapid.SliceOf(rapid.Byte()))

		input, err := PrecompileInput(s.pk, s.sig, s.context, s.msg)
		require.NoError(t, err, "PrecompileInput()")

		valid := make([]byte, 32)
		valid[31] = 1
		got, err := Precompile{}.Run(input)
		require.NoError(t, err)
		require.Equal(t, valid, got, "Run() with valid signature")

		offsets := struct{ pub, sig, c, context, msg int }{
			pub: 1,
			sig: 1 + s.v.PublicKeySize(),
			c:   1 + s.v.PublicKeySize() + s.v.SignatureSize(),
		}
		offsets.context = offsets.c + 1
		offsets.msg = offsets.context + len(s.context)

		bad := slices.Clone(input)
		switch rapid.IntRange(0, 5).Draw(t, "unhappy path") {
		case 0:
			bad[0] = byte(notEqual(t, genVariant, s.v, "wrong variant"))
		case 1:
			bad[0] = notEqual(t, rapid.Byte(), byte(s.v), "invalid variant")
		case 2:
			i := rapid.IntRange(offsets.sig, offsets.c-1).Draw(t, "tampered signature byte")
			bad[i] ^= notEqual(t, rapid.Byte(), 0, "mask")
		case 3:
			// Excludes the last byte of the message as that may be a valid
			// truncation of an empty message.
			bad = bad[:rapid.IntRange(0, offsets.msg-1).Draw(t, "truncate")]
		case 4:
			c := notEqual(t, rapid.Byte(), byte(len(s.context)), "wrong context length")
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

var precompileAddr = common.BytesToAddress([]byte("ML-DSA precompile"))

func init() {
	// TODO(arr4n): this is a hack to inject the precompile into geth.
	vm.PrecompiledContractsCancun[precompileAddr] = Precompile{}
}

func newEVM(t require.TestingT) *vm.EVM {
	sdb, err := state.New(common.Hash{}, state.NewDatabase(rawdb.NewMemoryDatabase()), nil)
	require.NoError(t, err, "state.New()")

	cfg := params.MergedTestChainConfig
	block := vm.BlockContext{
		BlockNumber: common.Big0,
		Time:        0,
		Random:      &common.Hash{},
		BaseFee:     common.Big0,
		CanTransfer: func(vm.StateDB, common.Address, *uint256.Int) bool { return true },
		Transfer:    func(vm.StateDB, common.Address, common.Address, *uint256.Int) {},
	}
	evm := vm.NewEVM(block, vm.TxContext{}, sdb, cfg, vm.Config{})

	rules := evm.ChainConfig().Rules(block.BlockNumber, block.Random != nil, block.Time)
	require.Truef(t, rules.IsCancun && !rules.IsPrague && !rules.IsVerkle, "%T.Rules() MUST be Cancun for precompile injection", cfg)
	return evm
}

var (
	deployer = vm.AccountRef(common.BytesToAddress([]byte("deployer")))
	caller   = vm.AccountRef(common.BytesToAddress([]byte("caller")))
)

func deploy(t require.TestingT, evm *vm.EVM, data []byte) (common.Address, error) {
	_, addr, _, err := evm.Create(deployer, data, 30e6, uint256.NewInt(0))
	return addr, err
}

var isValidSignatureABI abi.Method

func init() {
	bytes32, err := abi.NewType("bytes32", "", nil)
	if err != nil {
		panic(err)
	}
	bytes, err := abi.NewType("bytes", "", nil)
	if err != nil {
		panic(err)
	}
	isValidSignatureABI = abi.NewMethod(
		"isValidSignature", "isValidSignature", abi.Function, "view", false, false,
		abi.Arguments{{Type: bytes32}, {Type: bytes}},
		abi.Arguments{{Type: bytes32}}, // bytes4 is left-aligned so equivalent
	)
}

func isValidSignature(t require.TestingT, evm *vm.EVM, contract common.Address, hash common.Hash, sig []byte) ([]byte, uint64, error) {
	args, err := isValidSignatureABI.Inputs.Pack(hash, sig)
	require.NoError(t, err, "Pack()")
	const gas = 30e6
	ret, left, err := evm.StaticCall(caller, contract, slices.Concat(isValidSignatureABI.ID, args), gas)
	return ret, gas - left, err
}

func magicWord() []byte {
	w := make([]byte, 32)
	copy(w, ERC1271MagicValue[:])
	return w
}

func TestERC1271(t *testing.T) {
	evm := newEVM(t)

	rapid.Check(t, func(t *rapid.T) {
		snap := evm.StateDB.Snapshot()
		defer evm.StateDB.RevertToSnapshot(snap)

		s := drawSigned(t, rapid.SliceOfN(rapid.Byte(), 32, 32))
		hash := common.BytesToHash(s.msg)

		data, err := DeploymentData(s.pk, precompileAddr)
		require.NoError(t, err, "DeploymentData()")
		addr, err := deploy(t, evm, data)
		require.NoError(t, err, "deploy")

		code := evm.StateDB.GetCode(addr)
		require.Equal(t, slices.Concat([]byte{byte(s.v)}, s.pk.Bytes()), code[len(code)-1-s.v.PublicKeySize():], "deployed code suffix")

		sig, err := ERC1271Signature(s.v, s.sig, s.context)
		require.NoError(t, err, "ERC1271Signature()")

		ret, gas, err := isValidSignature(t, evm, addr, hash, sig)
		require.NoError(t, err, "isValidSignature()")
		require.Equal(t, magicWord(), ret, "isValidSignature() with valid signature")
		t.Logf("%s isValidSignature() gas: %d", s.v, gas)

		zero := make([]byte, 32)
		switch rapid.IntRange(0, 4).Draw(t, "unhappy path") {
		case 0:
			hash = common.Hash(notEqual(t, rapid.Custom(func(t *rapid.T) common.Hash {
				return common.BytesToHash(rapid.SliceOfN(rapid.Byte(), 32, 32).Draw(t, "h"))
			}), hash, "wrong hash"))
		case 1:
			i := rapid.IntRange(0, len(s.sig)-1).Draw(t, "tampered signature byte")
			sig[i] ^= notEqual(t, rapid.Byte(), 0, "mask")
		case 2:
			sig[len(s.sig)] = notEqual(t, rapid.Byte(), byte(len(s.context)), "wrong context length")
		case 3:
			sig = append(sig, rapid.SliceOfN(rapid.Byte(), 1, -1).Draw(t, "trailing bytes")...)
		case 4:
			sig = sig[:rapid.IntRange(0, len(sig)-1).Draw(t, "truncate")]
		}
		ret, _, err = isValidSignature(t, evm, addr, hash, sig)
		require.NoError(t, err, "isValidSignature()")
		require.Equal(t, zero, ret, "isValidSignature() with invalid signature")
	})
}

// TestERC1271TrailingBytes demonstrates why the ERC-1271 contract MUST check
// the length of the signature: the precompile treats trailing bytes as a
// prefix of the hash.
func TestERC1271TrailingBytes(t *testing.T) {
	evm := newEVM(t)

	rapid.Check(t, func(t *rapid.T) {
		snap := evm.StateDB.Snapshot()
		defer evm.StateDB.RevertToSnapshot(snap)

		// A message signed for a purpose other than ERC-1271.
		s := drawSigned(t, rapid.SliceOfN(rapid.Byte(), 33, -1))
		prefix, hash := s.msg[:len(s.msg)-32], common.BytesToHash(s.msg[len(s.msg)-32:])

		sig, err := ERC1271Signature(s.v, s.sig, s.context)
		require.NoError(t, err, "ERC1271Signature()")
		sig = append(sig, prefix...)

		got, err := Precompile{}.Run(slices.Concat([]byte{byte(s.v)}, s.pk.Bytes(), sig, hash[:]))
		require.NoError(t, err)
		require.NotEmpty(t, got, "precompile accepts trailing bytes as message prefix")

		data, err := DeploymentData(s.pk, precompileAddr)
		require.NoError(t, err, "DeploymentData()")
		addr, err := deploy(t, evm, data)
		require.NoError(t, err, "deploy")

		ret, _, err := isValidSignature(t, evm, addr, hash, sig)
		require.NoError(t, err, "isValidSignature()")
		require.Equal(t, make([]byte, 32), ret, "isValidSignature() with trailing bytes")
	})
}

func TestERC1271Constructor(t *testing.T) {
	evm := newEVM(t)

	rapid.Check(t, func(t *rapid.T) {
		snap := evm.StateDB.Snapshot()
		defer evm.StateDB.RevertToSnapshot(snap)

		v := genVariant.Draw(t, "variant")
		init, err := InitCode(v, precompileAddr)
		require.NoError(t, err, "InitCode()")
		pk := rapid.SliceOfN(rapid.Byte(), v.PublicKeySize(), v.PublicKeySize()).Draw(t, "public key")
		arg := slices.Concat([]byte{byte(v)}, pk)

		switch rapid.IntRange(0, 3).Draw(t, "unhappy path") {
		case 0:
			arg[0] = notEqual(t, rapid.Byte(), byte(v), "wrong variant")
		case 1:
			arg = arg[:rapid.IntRange(0, len(arg)-1).Draw(t, "truncate")]
		case 2:
			arg = append(arg, rapid.SliceOfN(rapid.Byte(), 1, -1).Draw(t, "extra")...)
		case 3:
			other := notEqual(t, genVariant, v, "other variant")
			arg = slices.Concat([]byte{byte(other)}, make([]byte, other.PublicKeySize()))
		}
		_, err = deploy(t, evm, slices.Concat(init, arg))
		require.ErrorIs(t, err, vm.ErrExecutionReverted)
	})
}

func TestERC1271WrongSelector(t *testing.T) {
	evm := newEVM(t)
	for _, v := range Variants() {
		data, err := DeploymentData(mustKey(t, v).PublicKey(), precompileAddr)
		require.NoError(t, err)
		addr, err := deploy(t, evm, data)
		require.NoError(t, err)

		_, _, err = evm.StaticCall(caller, addr, []byte{0xde, 0xad, 0xbe, 0xef}, 1e6)
		require.ErrorIs(t, err, vm.ErrExecutionReverted)
	}
}

func TestERC1271MissingPrecompile(t *testing.T) {
	evm := newEVM(t)
	missing := common.BytesToAddress([]byte("no precompile here"))

	for _, v := range Variants() {
		sk := mustKey(t, v)
		data, err := DeploymentData(sk.PublicKey(), missing)
		require.NoError(t, err)
		addr, err := deploy(t, evm, data)
		require.NoError(t, err)

		var hash common.Hash
		raw, err := sk.Sign(nil, hash[:], nil)
		require.NoError(t, err)
		sig, err := ERC1271Signature(v, raw, "")
		require.NoError(t, err)

		ret, _, err := isValidSignature(t, evm, addr, hash, sig)
		require.NoError(t, err)
		require.Equal(t, make([]byte, 32), ret, "fails closed")
	}
}

func mustKey(t *testing.T, v Variant) *mldsa.PrivateKey {
	t.Helper()
	sk, err := mldsa.GenerateKey(v.Parameters())
	require.NoError(t, err)
	return sk
}
