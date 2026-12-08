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

package qeys

import (
	"bytes"
	"crypto/mldsa"
	"slices"
	"testing"

	"github.com/ethereum/go-ethereum/accounts/abi"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/rawdb"
	"github.com/ethereum/go-ethereum/core/state"
	"github.com/ethereum/go-ethereum/core/vm"
	"github.com/ethereum/go-ethereum/params"
	"github.com/holiman/uint256"
	"github.com/stretchr/testify/require"
	"pgregory.net/rapid"

	"github.com/ava-labs/libevm/x/mldsaevm"
	"github.com/ava-labs/libevm/x/mldsaevm/internal/mldsatest"
	"github.com/ava-labs/libevm/x/mldsaevm/internal/paramset"
)

var precompileAddr = common.BytesToAddress([]byte("ML-DSA precompile"))

// A stubPrecompile ignores its input and always returns the same values.
type stubPrecompile struct {
	ret []byte
	err error
}

func (stubPrecompile) RequiredGas([]byte) uint64 { return 0 }

func (s stubPrecompile) Run([]byte) ([]byte, error) { return s.ret, s.err }

// misbehavingPrecompiles are stubs that return the precompile's validity flag
// in a way that MUST NOT be accepted.
var misbehavingPrecompiles = []struct {
	name string
	addr common.Address
	stub stubPrecompile
}{
	{
		name: "reverts with validity flag",
		stub: stubPrecompile{ret: []byte{31: 1}, err: vm.ErrExecutionReverted},
	},
	{
		name: "trailing bytes after validity flag",
		stub: stubPrecompile{ret: []byte{31: 1, 63: 0}},
	},
	{
		name: "32 bytes other than validity flag",
		// All bits set, so a bitwise check of the least significant bit is
		// insufficient.
		stub: stubPrecompile{ret: bytes.Repeat([]byte{0xff}, 32)},
	},
}

// wellBehavedStub returns the validity flag as the precompile does for a valid
// signature, demonstrating that [misbehavingPrecompiles] are only rejected
// because of their misbehaviour.
var wellBehavedStub = common.BytesToAddress([]byte("well-behaved stub"))

func init() {
	// TODO(arr4n): this is a hack to inject the precompile.
	vm.PrecompiledContractsCancun[precompileAddr] = mldsaevm.Precompile{}
	vm.PrecompiledContractsCancun[wellBehavedStub] = stubPrecompile{ret: []byte{31: 1}}
	for i := range misbehavingPrecompiles {
		p := &misbehavingPrecompiles[i]
		p.addr = common.BytesToAddress([]byte("stub: " + p.name))
		vm.PrecompiledContractsCancun[p.addr] = p.stub
	}
}

func newEVM(t require.TestingT) *vm.EVM {
	sdb, err := state.New(common.Hash{}, state.NewDatabase(rawdb.NewMemoryDatabase()), nil)
	require.NoError(t, err, "state.New(...)")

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

func create(evm *vm.EVM, data []byte) (common.Address, error) {
	_, addr, _, err := evm.Create(deployer, data, 30e6, uint256.NewInt(0))
	return addr, err
}

// A tb is the subset of [testing.TB] required by tests that are reused for
// mutation testing.
type tb interface {
	require.TestingT
	Helper()
}

// A deployFunc deploys a Qey's runtime code, returning its address. Tests of
// runtime behaviour accept a deployFunc so they can be reused for mutation
// testing.
type deployFunc func(t require.TestingT, evm *vm.EVM, pk *mldsa.PublicKey, precompile common.Address) common.Address

// deployInitCode deploys the output of [InitCode].
func deployInitCode(t require.TestingT, evm *vm.EVM, pk *mldsa.PublicKey, precompile common.Address) common.Address {
	data, err := InitCode(pk, precompile)
	require.NoErrorf(t, err, "InitCode(%s public key, ...)", pk.Parameters())
	addr, err := create(evm, data)
	require.NoError(t, err, "deploying InitCode() output")
	return addr
}

var isValidSignatureABI abi.Method

func init() {
	var hash, sig, res abi.Type
	for typ, dest := range map[string]*abi.Type{
		"bytes32": &hash,
		"bytes":   &sig,
		"bytes4":  &res,
	} {
		var err error
		*dest, err = abi.NewType(typ, "", nil)
		if err != nil {
			panic(err)
		}
	}
	isValidSignatureABI = abi.NewMethod(
		"isValidSignature", "isValidSignature", abi.Function, "view", false, false,
		abi.Arguments{{Type: hash}, {Type: sig}},
		abi.Arguments{{Type: res}},
	)
}

func isValidSignature(t require.TestingT, evm *vm.EVM, contract common.Address, hash common.Hash, sig []byte) (ret []byte, gasUsed uint64, _ error) {
	args, err := isValidSignatureABI.Inputs.Pack(hash, sig)
	require.NoErrorf(t, err, "%T.Inputs.Pack(hash, signature)", isValidSignatureABI)
	const gas = 30e6
	ret, left, err := evm.StaticCall(caller, contract, slices.Concat(isValidSignatureABI.ID, args), gas)
	return ret, gas - left, err
}

// magicWord is the ERC-1271 magic value, 0x1626ba7e, as a left-aligned word.
func magicWord() []byte {
	return []byte{0x16, 0x26, 0xba, 0x7e, 31: 0}
}

func TestQeyDeployedCode(t *testing.T) {
	rapid.Check(t, qeyDeployedCodeProp(t))
}

func FuzzQeyDeployedCode(f *testing.F) {
	f.Fuzz(rapid.MakeFuzz(qeyDeployedCodeProp(f)))
}

func qeyDeployedCodeProp(t require.TestingT) func(*rapid.T) {
	evm := newEVM(t)

	return func(t *rapid.T) {
		snap := evm.StateDB.Snapshot()
		defer evm.StateDB.RevertToSnapshot(snap)

		s := mldsatest.DrawSigned(t, rapid.Just([]byte{}))
		addr := deployInitCode(t, evm, s.SK.PublicKey(), precompileAddr)

		wantHash, err := CodeHash(s.SK.PublicKey(), precompileAddr)
		require.NoErrorf(t, err, "CodeHash(%s public key, ...)", s.Params())
		require.Equal(t, wantHash, evm.StateDB.GetCodeHash(addr), "CodeHash() vs hash of deployed code")

		code := evm.StateDB.GetCode(addr)
		v, _ := paramset.Selector(s.Params())
		require.Equal(t, slices.Concat([]byte{v}, s.SK.PublicKey().Bytes()), code[len(code)-1-s.Params().PublicKeySize():], "deployed code suffix; want selector || public key")
	}
}

func TestQey(t *testing.T) {
	rapid.Check(t, qeyProp(t, deployInitCode))
}

func FuzzQey(f *testing.F) {
	f.Fuzz(rapid.MakeFuzz(qeyProp(f, deployInitCode)))
}

func qeyProp(t require.TestingT, deploy deployFunc) func(*rapid.T) {
	evm := newEVM(t)

	return func(t *rapid.T) {
		snap := evm.StateDB.Snapshot()
		defer evm.StateDB.RevertToSnapshot(snap)

		s := mldsatest.DrawSigned(t, rapid.SliceOfN(rapid.Byte(), 32, 32))
		hash := common.BytesToHash(s.Msg)
		addr := deploy(t, evm, s.SK.PublicKey(), precompileAddr)

		sig, err := Signature(s.Params(), s.Sig, s.Context)
		require.NoErrorf(t, err, "Signature(%s, ...)", s.Params())

		ret, gas, err := isValidSignature(t, evm, addr, hash, sig)
		require.NoError(t, err, "isValidSignature(<valid signature>)")
		require.Equal(t, magicWord(), ret, "isValidSignature(<valid signature>)")
		t.Logf("%s isValidSignature() gas: %d", s.Params(), gas)

		zero := make([]byte, 32)
		corruptions := map[string]func(){
			"wrong hash": func() {
				hash = common.Hash(mldsatest.NotEqual(t, rapid.Custom(func(t *rapid.T) common.Hash {
					return common.BytesToHash(rapid.SliceOfN(rapid.Byte(), 32, 32).Draw(t, "h"))
				}), hash, "wrong hash"))
			},
			"tampered signature": func() {
				i := rapid.IntRange(0, len(s.Sig)-1).Draw(t, "tampered signature byte")
				sig[i] ^= mldsatest.NotEqual(t, rapid.Byte(), 0, "mask")
			},
			"wrong context length": func() {
				sig[len(s.Sig)] = mldsatest.NotEqual(t, rapid.Byte(), byte(len(s.Context)), "wrong context length")
			},
			"trailing bytes": func() {
				sig = append(sig, rapid.SliceOfN(rapid.Byte(), 1, -1).Draw(t, "trailing bytes")...)
			},
			"truncated": func() {
				sig = sig[:rapid.IntRange(0, len(sig)-1).Draw(t, "truncate")]
			},
		}
		unhappy := mldsatest.DrawAndCall(t, corruptions, "unhappy path")
		ret, _, err = isValidSignature(t, evm, addr, hash, sig)
		require.NoErrorf(t, err, "isValidSignature(<%s>)", unhappy)
		require.Equalf(t, zero, ret, "isValidSignature(<%s>)", unhappy)
	}
}

// TestQeyTrailingBytes demonstrates why a Qey MUST check
// the length of the signature: the precompile treats trailing bytes as a
// prefix of the hash.
func TestQeyTrailingBytes(t *testing.T) {
	rapid.Check(t, qeyTrailingBytesProp(t, deployInitCode))
}

func FuzzQeyTrailingBytes(f *testing.F) {
	f.Fuzz(rapid.MakeFuzz(qeyTrailingBytesProp(f, deployInitCode)))
}

func qeyTrailingBytesProp(t require.TestingT, deploy deployFunc) func(*rapid.T) {
	evm := newEVM(t)

	return func(t *rapid.T) {
		snap := evm.StateDB.Snapshot()
		defer evm.StateDB.RevertToSnapshot(snap)

		// A message signed for a purpose other than ERC-1271.
		s := mldsatest.DrawSigned(t, rapid.SliceOfN(rapid.Byte(), 33, -1))
		prefix, hash := s.Msg[:len(s.Msg)-32], common.BytesToHash(s.Msg[len(s.Msg)-32:])

		sig, err := Signature(s.Params(), s.Sig, s.Context)
		require.NoErrorf(t, err, "Signature(%s, ...)", s.Params())
		sig = append(sig, prefix...)

		// The input that a Qey would build without a length check.
		v, _ := paramset.Selector(s.Params())
		input := slices.Concat([]byte{v}, s.SK.PublicKey().Bytes(), sig, hash[:])
		got, err := mldsaevm.Precompile{}.Run(input)
		require.NoErrorf(t, err, "%T.Run(<trailing bytes as message prefix>)", mldsaevm.Precompile{})
		require.NotEmptyf(t, got, "%T.Run(<trailing bytes as message prefix>)", mldsaevm.Precompile{})

		addr := deploy(t, evm, s.SK.PublicKey(), precompileAddr)
		ret, _, err := isValidSignature(t, evm, addr, hash, sig)
		require.NoError(t, err, "isValidSignature(<trailing bytes>)")
		require.Equal(t, make([]byte, 32), ret, "isValidSignature(<trailing bytes>)")
	}
}

func TestQeyConstructor(t *testing.T) {
	rapid.Check(t, qeyConstructorProp(t))
}

func FuzzQeyConstructor(f *testing.F) {
	f.Fuzz(rapid.MakeFuzz(qeyConstructorProp(f)))
}

func qeyConstructorProp(t require.TestingT) func(*rapid.T) {
	evm := newEVM(t)

	return func(t *rapid.T) {
		snap := evm.StateDB.Snapshot()
		defer evm.StateDB.RevertToSnapshot(snap)

		s := mldsatest.DrawSigned(t, rapid.Just([]byte{}))
		params := s.Params()
		init, err := InitCode(s.SK.PublicKey(), precompileAddr)
		require.NoErrorf(t, err, "InitCode(%s public key, ...)", params)
		arg := s.SK.PublicKey().Bytes()
		init = init[:len(init)-len(arg)]

		corruptions := map[string]func(){
			"truncated": func() {
				arg = arg[:rapid.IntRange(0, len(arg)-1).Draw(t, "truncate")]
			},
			"extra bytes": func() {
				arg = append(arg, rapid.SliceOfN(rapid.Byte(), 1, -1).Draw(t, "extra")...)
			},
			"other parameters' length": func() {
				other := mldsatest.NotEqual(t, mldsatest.GenParameters, params, "other parameters")
				arg = make([]byte, other.PublicKeySize())
			},
		}
		unhappy := mldsatest.DrawAndCall(t, corruptions, "unhappy path")
		_, err = create(evm, slices.Concat(init, arg))
		require.ErrorIsf(t, err, vm.ErrExecutionReverted, "deploying %s init code with public key of %s", params, unhappy)
	}
}

func TestQeyWrongSelector(t *testing.T) {
	testQeyWrongSelector(t, deployInitCode)
}

func testQeyWrongSelector(t tb, deploy deployFunc) {
	evm := newEVM(t)
	for _, params := range paramset.All() {
		addr := deploy(t, evm, mldsatest.MustKey(t, params).PublicKey(), precompileAddr)

		calldata := []byte{0xde, 0xad, 0xbe, 0xef}
		ret, _, err := evm.StaticCall(caller, addr, calldata, 1e6)
		require.ErrorIsf(t, err, vm.ErrExecutionReverted, "%T.StaticCall(..., %#x, ...)", evm, calldata)
		// We might want to revert with Solidity-like `Error` data in the future.
		require.Emptyf(t, ret, "%T.StaticCall(..., %#x, ...) revert data", evm, calldata)
	}
}

func TestQeyConstructorNonZeroValue(t *testing.T) {
	evm := newEVM(t)
	value := uint256.NewInt(1)

	for _, params := range paramset.All() {
		data, err := InitCode(mldsatest.MustKey(t, params).PublicKey(), precompileAddr)
		require.NoErrorf(t, err, "InitCode(%s public key, ...)", params)

		_, _, _, err = evm.Create(deployer, data, 30e6, value)
		require.ErrorIsf(t, err, vm.ErrExecutionReverted, "%T.Create(..., <InitCode() output>, ..., value = %v)", evm, value)
	}
}

func TestQeyNonZeroValue(t *testing.T) {
	rapid.Check(t, qeyNonZeroValueProp(t, deployInitCode))
}

func FuzzQeyNonZeroValue(f *testing.F) {
	f.Fuzz(rapid.MakeFuzz(qeyNonZeroValueProp(f, deployInitCode)))
}

func qeyNonZeroValueProp(t require.TestingT, deploy deployFunc) func(*rapid.T) {
	evm := newEVM(t)

	return func(t *rapid.T) {
		snap := evm.StateDB.Snapshot()
		defer evm.StateDB.RevertToSnapshot(snap)

		s := mldsatest.DrawSigned(t, rapid.SliceOfN(rapid.Byte(), 32, 32))
		hash := common.BytesToHash(s.Msg)
		addr := deploy(t, evm, s.SK.PublicKey(), precompileAddr)

		sig, err := Signature(s.Params(), s.Sig, s.Context)
		require.NoErrorf(t, err, "Signature(%s, ...)", s.Params())
		args, err := isValidSignatureABI.Inputs.Pack(hash, sig)
		require.NoErrorf(t, err, "%T.Inputs.Pack(hash, signature)", isValidSignatureABI)
		calldata := slices.Concat(isValidSignatureABI.ID, args)

		ret, _, err := evm.Call(caller, addr, calldata, 30e6, uint256.NewInt(0))
		require.NoErrorf(t, err, "%T.Call(..., <valid signature>, ..., value = 0)", evm)
		require.Equalf(t, magicWord(), ret, "%T.Call(..., <valid signature>, ..., value = 0)", evm)

		genValue := rapid.Custom(func(t *rapid.T) uint256.Int {
			return *new(uint256.Int).SetBytes(rapid.SliceOfN(rapid.Byte(), 32, 32).Draw(t, "bytes"))
		})
		value := mldsatest.NotEqual(t, genValue, uint256.Int{}, "value")
		ret, _, err = evm.Call(caller, addr, calldata, 30e6, &value)
		require.ErrorIsf(t, err, vm.ErrExecutionReverted, "%T.Call(..., <valid signature>, ..., value = %v)", evm, &value)
		// We might want to revert with Solidity-like `Error` data in the future.
		require.Emptyf(t, ret, "%T.Call(..., <valid signature>, ..., value = %v) revert data", evm, &value)
	}
}

func TestQeyMissingPrecompile(t *testing.T) {
	testQeyMissingPrecompile(t, deployInitCode)
}

func testQeyMissingPrecompile(t tb, deploy deployFunc) {
	evm := newEVM(t)
	missing := common.BytesToAddress([]byte("no precompile here"))

	for _, params := range paramset.All() {
		sk := mldsatest.MustKey(t, params)
		addr := deploy(t, evm, sk.PublicKey(), missing)

		var hash common.Hash
		raw, err := sk.Sign(nil, hash[:], nil)
		require.NoErrorf(t, err, "%T.Sign(...)", sk)
		sig, err := Signature(params, raw, "")
		require.NoErrorf(t, err, "Signature(%s, ...)", params)

		ret, _, err := isValidSignature(t, evm, addr, hash, sig)
		require.NoError(t, err, "isValidSignature() with missing precompile")
		require.Equal(t, make([]byte, 32), ret, "isValidSignature() with missing precompile")
	}
}

func TestQeyMisbehavingPrecompile(t *testing.T) {
	testQeyMisbehavingPrecompile(t, deployInitCode)
}

func testQeyMisbehavingPrecompile(t tb, deploy deployFunc) {
	evm := newEVM(t)

	for _, params := range paramset.All() {
		sk := mldsatest.MustKey(t, params)
		var hash common.Hash
		sig, err := Signature(params, make([]byte, params.SignatureSize()), "")
		require.NoErrorf(t, err, "Signature(%s, ...)", params)

		addr := deploy(t, evm, sk.PublicKey(), wellBehavedStub)
		ret, _, err := isValidSignature(t, evm, addr, hash, sig)
		require.NoError(t, err, "isValidSignature() with well-behaved stub precompile")
		require.Equal(t, magicWord(), ret, "isValidSignature() with well-behaved stub precompile")

		for _, p := range misbehavingPrecompiles {
			addr := deploy(t, evm, sk.PublicKey(), p.addr)
			ret, _, err := isValidSignature(t, evm, addr, hash, sig)
			require.NoErrorf(t, err, "isValidSignature() with stub precompile that %s", p.name)
			require.Equalf(t, make([]byte, 32), ret, "isValidSignature() with stub precompile that %s", p.name)
		}
	}
}
