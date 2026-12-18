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

package quill

import (
	"bytes"
	"crypto/mldsa"
	"slices"
	"strings"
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

	"github.com/ava-labs/libevm/x/evmpqsig"
	"github.com/ava-labs/libevm/x/evmpqsig/internal/mldsatest"
	"github.com/ava-labs/libevm/x/evmpqsig/internal/mldsautils"
	"github.com/ava-labs/libevm/x/evmpqsig/internal/paramset"

	_ "embed"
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
var misbehavingPrecompiles = []*struct {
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

// allSigsValidStub returns the validity flag as the precompile does for a valid
// signature, demonstrating that [misbehavingPrecompiles] are only rejected
// because of their misbehaviour.
var allSigsValidStub = common.BytesToAddress([]byte("well-behaved stub"))

func init() {
	// TODO(arr4n): this is a hack to inject the precompile.
	vm.PrecompiledContractsCancun[precompileAddr] = evmpqsig.MLDSAPrecompile{}
	vm.PrecompiledContractsCancun[allSigsValidStub] = stubPrecompile{ret: []byte{31: 1}}
	for _, p := range misbehavingPrecompiles {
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

func create(evm *vm.EVM, data []byte) (ret []byte, _ common.Address, _ error) {
	ret, addr, _, err := evm.Create(deployer, data, 30e6, uint256.NewInt(0))
	return ret, addr, err
}

// A tb is the subset of [testing.TB] required by tests that are reused for
// mutation testing.
type tb interface {
	require.TestingT
	Helper()
}

// A deployFunc deploys a Quill Verifier's runtime code, returning its address.
// Tests of runtime behaviour accept a deployFunc so they can be reused for
// mutation testing.
type deployFunc func(t require.TestingT, evm *vm.EVM, pk *mldsa.PublicKey, context string, precompile common.Address) common.Address

var _ deployFunc = deployInitCode

// deployInitCode deploys the output of [InitCode].
func deployInitCode(t require.TestingT, evm *vm.EVM, pk *mldsa.PublicKey, context string, precompile common.Address) common.Address {
	data, err := InitCode[evmpqsig.MLDSA](pk, context, precompile)
	require.NoErrorf(t, err, "InitCode(%s public key, ...)", pk.Parameters())

	_, addr, err := create(evm, data)
	require.NoErrorf(t, err, "deploying InitCode() output")
	return addr
}

var (
	//go:embed testdata/ERC1271.abi
	erc1271ABIJSON      string
	isValidSignatureABI abi.Method
)

func init() {
	erc1271, err := abi.JSON(strings.NewReader(erc1271ABIJSON))
	if err != nil {
		panic(err)
	}
	isValidSignatureABI = erc1271.Methods["isValidSignature"]
}

func TestMagicValue(t *testing.T) {
	require.Equalf(t, mldsatest.MagicWord()[:4], isValidSignatureABI.ID, "isValidSignature() selector from ERC-1271 ABI")
}

func isValidSignature(t require.TestingT, evm *vm.EVM, contract common.Address, hash common.Hash, sig []byte) (ret []byte, gasUsed uint64, _ error) {
	args, err := isValidSignatureABI.Inputs.Pack(hash, sig)
	require.NoErrorf(t, err, "%T.Inputs.Pack(hash, signature)", isValidSignatureABI)
	const gas = 30e6
	ret, left, err := evm.StaticCall(caller, contract, slices.Concat(isValidSignatureABI.ID, args), gas)
	return ret, gas - left, err
}

func TestQuillDeployedCode(t *testing.T) {
	rapid.Check(t, quillDeployedCodeProp(t))
}

func FuzzQuillDeployedCode(f *testing.F) {
	f.Fuzz(rapid.MakeFuzz(quillDeployedCodeProp(f)))
}

func quillDeployedCodeProp(t require.TestingT) func(*rapid.T) {
	evm := newEVM(t)

	return func(t *rapid.T) {
		snap := evm.StateDB.Snapshot()
		defer evm.StateDB.RevertToSnapshot(snap)

		s := mldsatest.DrawSigned(t, rapid.Just([]byte{}))
		addr := deployInitCode(t, evm, s.SK.PublicKey(), s.Context, precompileAddr)

		initHash, err := InitCodeHash[evmpqsig.MLDSA](s.SK.PublicKey(), s.Context, precompileAddr)
		require.NoErrorf(t, err, "InitCodeHash(%s public key, ...)", s.Params())
		init, err := InitCode[evmpqsig.MLDSA](s.SK.PublicKey(), s.Context, precompileAddr)
		require.NoErrorf(t, err, "InitCode(%s public key, ...)", s.Params())
		salt := mldsatest.GenHash.Draw(t, "salt")
		_, addr2, _, err := evm.Create2(deployer, init, 30e6, uint256.NewInt(0), new(uint256.Int).SetBytes(salt[:]))
		require.NoErrorf(t, err, "%T.Create2(..., InitCode(), ...)", evm)
		require.Equalf(t, crypto.CreateAddress2(deployer.Address(), salt, initHash[:]), addr2, "crypto.CreateAddress2(deployer, salt, InitCodeHash()) vs CREATE2 address")

		wantHash, err := CodeHash[evmpqsig.MLDSA](s.SK.PublicKey(), s.Context, precompileAddr)
		require.NoErrorf(t, err, "CodeHash(%s public key, ...)", s.Params())
		require.Equal(t, wantHash, evm.StateDB.GetCodeHash(addr), "CodeHash() vs hash of deployed code")

		got := evm.StateDB.GetCode(addr)
		v, _ := paramset.Selector(s.Params())
		if wantSuffix := slices.Concat([]byte{v}, s.SK.PublicKey().Bytes(), lengthWord(len(s.Context)), []byte(s.Context)); !bytes.HasSuffix(got, wantSuffix) {
			t.Fatalf("Deployed code has incorrect suffix\ngot: %#x\nwant suffix (selector || public key || context length || context):%#x", got, wantSuffix)
		}
	}
}

func TestQuill(t *testing.T) {
	rapid.Check(t, quillProp(t, deployInitCode))
}

func FuzzQuill(f *testing.F) {
	f.Fuzz(rapid.MakeFuzz(quillProp(f, deployInitCode)))
}

func quillProp(t require.TestingT, deploy deployFunc) func(*rapid.T) {
	evm := newEVM(t)

	return func(t *rapid.T) {
		snap := evm.StateDB.Snapshot()
		defer evm.StateDB.RevertToSnapshot(snap)

		hash, s := mldsatest.DrawSignedHash(t)
		addr := deploy(t, evm, s.SK.PublicKey(), s.Context, precompileAddr)

		got, gas, err := isValidSignature(t, evm, addr, hash, s.Sig)
		mldsatest.RequireQuillAcceptSig(t, got, err, "isValidSignature(<valid signature>)")
		t.Logf("%s isValidSignature() gas: %d", s.Params(), gas)

		corruptions := map[string]func(){
			"wrong hash": func() {
				hash = mldsatest.NotEqual(t, mldsatest.GenHash, hash, "wrong hash")
			},
			"tampered signature": func() {
				mldsatest.TamperWith(t, s.Sig, "signature")
			},
			"Quill Verifier with other context": func() {
				other := mldsatest.NotEqual(t, mldsatest.GenContext, s.Context, "other context")
				addr = deploy(t, evm, s.SK.PublicKey(), other, precompileAddr)
			},
			"trailing bytes": func() {
				s.Sig = append(s.Sig, rapid.SliceOfN(rapid.Byte(), 1, -1).Draw(t, "trailing bytes")...)
			},
			"truncated": func() {
				s.Sig = s.Sig[:rapid.IntRange(0, len(s.Sig)-1).Draw(t, "truncate")]
			},
		}
		unhappy := mldsatest.DrawAndCall(t, corruptions, "unhappy path")
		got, _, err = isValidSignature(t, evm, addr, hash, s.Sig)
		mldsatest.RequireQuillRejectSig(t, got, err, "isValidSignature(<%s>)", unhappy)
	}
}

// TestQuillTrailingBytes demonstrates why a Quill Verifier MUST pass the ABI
// length of the signature to the precompile instead of the expected length: the
// precompile would otherwise treat trailing bytes as a prefix of the hash.
func TestQuillTrailingBytes(t *testing.T) {
	rapid.Check(t, quillTrailingBytesProp(t, deployInitCode))
}

func FuzzQuillTrailingBytes(f *testing.F) {
	f.Fuzz(rapid.MakeFuzz(quillTrailingBytesProp(f, deployInitCode)))
}

func split(src []byte, index int) (left, right []byte) {
	return src[:index], src[index:]
}

func quillTrailingBytesProp(t require.TestingT, deploy deployFunc) func(*rapid.T) {
	evm := newEVM(t)

	return func(t *rapid.T) {
		snap := evm.StateDB.Snapshot()
		defer evm.StateDB.RevertToSnapshot(snap)

		// The key holder signs a message for another purpose, which the
		// attacker has arranged to end with the hash of a transaction they want
		// approved.
		s := mldsatest.DrawSigned(t, rapid.SliceOfN(rapid.Byte(), 33, -1))

		prefix, suffix := split(s.Msg, len(s.Msg)-32)
		hijackedHash := common.BytesToHash(suffix)

		smuggler := slices.Concat(s.Sig, prefix)
		v, _ := paramset.Selector(s.Params())
		inputWithSigLen := func(n int) []byte {
			return slices.Concat(
				[]byte{v}, s.SK.PublicKey().Bytes(), lengthWord(len(s.Context)), []byte(s.Context),
				lengthWord(n), smuggler, hijackedHash[:],
			)
		}

		// A Quill Verifier that passed the expected signature length would have
		// the precompile accept, because
		// (smuggler || hijackedHash) == (sig || msg).
		got, err := evmpqsig.MLDSAPrecompile{}.Run(inputWithSigLen(len(s.Sig)))
		mldsatest.RequirePrecompileAcceptSig(t, got, err, "%T.Run(<trailing bytes as message prefix>)", evmpqsig.MLDSAPrecompile{})
		// But the ABI length is that of the smuggler, which the precompile
		// rejects, as does the Quill Verifier that passes it.
		got, err = evmpqsig.MLDSAPrecompile{}.Run(inputWithSigLen(len(smuggler)))
		mldsatest.RequirePrecompileRejectSig(t, got, err, "%T.Run(<trailing bytes with their length>)", evmpqsig.MLDSAPrecompile{})
		addr := deploy(t, evm, s.SK.PublicKey(), s.Context, precompileAddr)
		got, _, err = isValidSignature(t, evm, addr, hijackedHash, smuggler)
		mldsatest.RequireQuillRejectSig(t, got, err, "isValidSignature(<trailing bytes>)")
	}
}

func TestQuillConstructor(t *testing.T) {
	rapid.Check(t, quillConstructorProp(t))
}

func FuzzQuillConstructor(f *testing.F) {
	f.Fuzz(rapid.MakeFuzz(quillConstructorProp(f)))
}

func quillConstructorProp(t require.TestingT) func(*rapid.T) {
	evm := newEVM(t)

	return func(t *rapid.T) {
		snap := evm.StateDB.Snapshot()
		defer evm.StateDB.RevertToSnapshot(snap)

		s := mldsatest.DrawSigned(t, rapid.Just([]byte{}))
		params := s.Params()
		data, err := InitCode[evmpqsig.MLDSA](s.SK.PublicKey(), s.Context, precompileAddr)
		require.NoErrorf(t, err, "InitCode(%s public key, ...)", params)

		ctx := slices.Concat(lengthWord(len(s.Context)), []byte(s.Context)) // c || context
		init, arg := split(data, len(data)-params.PublicKeySize()-len(ctx)) // arg = pk || c || context

		corruptions := map[string]func(){
			"truncated": func() {
				arg = arg[:rapid.IntRange(0, len(arg)-1).Draw(t, "truncate")]
			},
			"extra bytes": func() {
				arg = append(arg, rapid.SliceOfN(rapid.Byte(), 1, -1).Draw(t, "extra")...)
			},
			"other parameters' length": func() {
				other := mldsatest.NotEqual(t, mldsatest.GenParameters, params, "other parameters")
				arg = slices.Concat(make([]byte, other.PublicKeySize()), ctx)
			},
		}
		unhappy := mldsatest.DrawAndCall(t, corruptions, "unhappy path")
		got, _, err := create(evm, slices.Concat(init, arg))
		mldsatest.RequireRevertEmpty(t, got, err, "deploying %s init code with public key of %s", params, unhappy)
	}
}

func TestZeroPublicKey(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		params := mldsatest.GenParameters.Draw(t, "parameters")
		rho := mldsatest.GenHash.Draw(t, "rho")
		pk, err := mldsatest.ZeroT1PublicKey(params, rho)
		require.NoErrorf(t, err, "mldsatest.ZeroT1PublicKey(%s, %#x)", params, rho)
		context := mldsatest.GenContext.Draw(t, "context")

		_, err = InitCode[evmpqsig.MLDSA](pk, context, precompileAddr)
		require.ErrorIsf(t, err, mldsautils.ErrZeroPublicKey, "InitCode(<zero %s public key>, ...)", params)
		_, err = CodeHash[evmpqsig.MLDSA](pk, context, precompileAddr)
		require.ErrorIsf(t, err, mldsautils.ErrZeroPublicKey, "CodeHash(<zero %s public key>, ...)", params)
		_, err = InitCodeHash[evmpqsig.MLDSA](pk, context, precompileAddr)
		require.ErrorIsf(t, err, mldsautils.ErrZeroPublicKey, "InitCodeHash(<zero %s public key>, ...)", params)
	})
}

func TestQuillWrongSelector(t *testing.T) {
	rapid.Check(t, quillWrongSelectorProp(t, deployInitCode))
}

func FuzzQuillWrongSelector(f *testing.F) {
	f.Fuzz(rapid.MakeFuzz(quillWrongSelectorProp(f, deployInitCode)))
}

func quillWrongSelectorProp(t tb, deploy deployFunc) func(*rapid.T) {
	evm := newEVM(t)

	var magic [4]byte
	copy(magic[:], mldsatest.MagicWord())

	selGen := rapid.Custom(func(t *rapid.T) (sel [4]byte) {
		copy(sel[:], rapid.SliceOfN(rapid.Byte(), 4, 4).Draw(t, "selector"))
		return
	})

	return func(t *rapid.T) {
		for _, params := range paramset.All() {
			addr := deploy(t, evm, mldsatest.MustKey(t, params).PublicKey(), "", precompileAddr)

			calldata := mldsatest.NotEqual(t, selGen, magic, "invalid selector")
			got, _, err := evm.StaticCall(caller, addr, calldata[:], 1e6)
			// TODO(arr4n) we might want to revert with Solidity-like `Error` data
			// for precise targeting of unhappy paths.
			mldsatest.RequireRevertEmpty(t, got, err, "%T.StaticCall(..., %#x, ...)", evm, calldata)
		}
	}
}

func TestQuillConstructorNonZeroValue(t *testing.T) {
	evm := newEVM(t)
	value := uint256.NewInt(1)

	for _, params := range paramset.All() {
		data, err := InitCode[evmpqsig.MLDSA](mldsatest.MustKey(t, params).PublicKey(), "", precompileAddr)
		require.NoErrorf(t, err, "InitCode(%s public key, ...)", params)

		got, _, _, err := evm.Create(deployer, data, 30e6, value)
		mldsatest.RequireRevertEmpty(t, got, err, "%T.Create(..., <InitCode() output>, ..., value = %v)", evm, value)
	}
}

func TestQuillNonZeroValue(t *testing.T) {
	rapid.Check(t, quillNonZeroValueProp(t, deployInitCode))
}

func FuzzQuillNonZeroValue(f *testing.F) {
	f.Fuzz(rapid.MakeFuzz(quillNonZeroValueProp(f, deployInitCode)))
}

func quillNonZeroValueProp(t require.TestingT, deploy deployFunc) func(*rapid.T) {
	evm := newEVM(t)

	return func(t *rapid.T) {
		snap := evm.StateDB.Snapshot()
		defer evm.StateDB.RevertToSnapshot(snap)

		hash, s := mldsatest.DrawSignedHash(t)
		addr := deploy(t, evm, s.SK.PublicKey(), s.Context, precompileAddr)

		args, err := isValidSignatureABI.Inputs.Pack(hash, s.Sig)
		require.NoErrorf(t, err, "%T.Inputs.Pack(hash, signature)", isValidSignatureABI)
		calldata := slices.Concat(isValidSignatureABI.ID, args)

		got, _, err := evm.Call(caller, addr, calldata, 30e6, uint256.NewInt(0))
		mldsatest.RequireQuillAcceptSig(t, got, err, "%T.Call(..., <valid signature>, ..., value = 0)", evm)

		genValue := rapid.Custom(func(t *rapid.T) uint256.Int {
			return *new(uint256.Int).SetBytes(rapid.SliceOfN(rapid.Byte(), 32, 32).Draw(t, "bytes"))
		})
		value := mldsatest.NotEqual(t, genValue, uint256.Int{}, "value")
		got, _, err = evm.Call(caller, addr, calldata, 30e6, &value)
		mldsatest.RequireRevertEmpty(t, got, err, "%T.Call(..., <valid signature>, ..., value = %v)", evm, &value)
	}
}

func TestQuillMissingPrecompile(t *testing.T) {
	testQuillMissingPrecompile(t, deployInitCode)
}

func testQuillMissingPrecompile(t tb, deploy deployFunc) {
	evm := newEVM(t)
	missing := common.BytesToAddress([]byte("no precompile here"))

	for _, params := range paramset.All() {
		sk := mldsatest.MustKey(t, params)
		addr := deploy(t, evm, sk.PublicKey(), "", missing)

		var hash common.Hash
		sig, err := sk.Sign(nil, hash[:], nil)
		require.NoErrorf(t, err, "%T.Sign(...)", sk)

		got, _, err := isValidSignature(t, evm, addr, hash, sig)
		mldsatest.RequireQuillRejectSig(t, got, err, "isValidSignature() with missing precompile equivalent to failed verification")
	}
}

func TestQuillMisbehavingPrecompile(t *testing.T) {
	testQuillMisbehavingPrecompile(t, deployInitCode)
}

func testQuillMisbehavingPrecompile(t tb, deploy deployFunc) {
	evm := newEVM(t)

	for _, params := range paramset.All() {
		sk := mldsatest.MustKey(t, params)
		var (
			hash common.Hash
			sig  = make([]byte, params.SignatureSize())
		)
		addr := deploy(t, evm, sk.PublicKey(), "", allSigsValidStub)
		got, _, err := isValidSignature(t, evm, addr, hash, sig)
		mldsatest.RequireQuillAcceptSig(t, got, err, "isValidSignature() with well-behaved stub precompile")

		for _, p := range misbehavingPrecompiles {
			addr := deploy(t, evm, sk.PublicKey(), "", p.addr)
			got, _, err := isValidSignature(t, evm, addr, hash, sig)
			mldsatest.RequireQuillRejectSig(t, got, err, "isValidSignature() with stub precompile that %s", p.name)
		}
	}
}
