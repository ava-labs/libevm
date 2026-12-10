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
	"crypto/mldsa"
	_ "embed"
	"encoding/hex"
	"slices"
	"strings"
	"testing"

	"github.com/ethereum/go-ethereum/accounts/abi"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/vm"
	"github.com/holiman/uint256"
	"github.com/stretchr/testify/require"
	"pgregory.net/rapid"

	"github.com/ava-labs/libevm/x/mldsaevm/internal/mldsatest"
)

//go:generate solc-v0.5.17 --abi --bin --overwrite -o testdata testdata/QeyReference.sol

var (
	//go:embed testdata/QeyReference.abi
	referenceABIJSON string
	//go:embed testdata/QeyReference.bin
	referenceBinHex string

	referenceABI abi.ABI
	referenceBin []byte
)

func init() {
	var err error
	referenceABI, err = abi.JSON(strings.NewReader(referenceABIJSON))
	if err != nil {
		panic(err)
	}
	referenceBin, err = hex.DecodeString(strings.TrimSpace(referenceBinHex))
	if err != nil {
		panic(err)
	}
}

// deployReference deploys testdata/QeyReference.sol, the Solidity equivalent
// of a Qey.
func deployReference(t require.TestingT, evm *vm.EVM, pk *mldsa.PublicKey, context string, precompile common.Address) common.Address {
	args, err := referenceABI.Pack("", pk.Bytes(), []byte(context), precompile)
	require.NoErrorf(t, err, "%T.Pack(<constructor arguments>)", referenceABI)
	_, addr, err := create(evm, slices.Concat(referenceBin, args))
	require.NoError(t, err, "deploying QeyReference")
	return addr
}

// TestQeyDifferential demonstrates that a Qey returns the same as the Solidity
// reference implementation, except that where the reference's ABI decoder
// reverts, a Qey MAY instead reject the signature.
func TestQeyDifferential(t *testing.T) {
	rapid.Check(t, qeyDifferentialProp(t, deployInitCode))
}

func FuzzQeyDifferential(f *testing.F) {
	f.Fuzz(rapid.MakeFuzz(qeyDifferentialProp(f, deployInitCode)))
}

func qeyDifferentialProp(t require.TestingT, deploy deployFunc) func(*rapid.T) {
	evm := newEVM(t)

	return func(t *rapid.T) {
		snap := evm.StateDB.Snapshot()
		defer evm.StateDB.RevertToSnapshot(snap)

		hash, s := mldsatest.DrawSignedHash(t)
		qey := deploy(t, evm, s.SK.PublicKey(), s.Context, precompileAddr)
		ref := deployReference(t, evm, s.SK.PublicKey(), s.Context, precompileAddr)

		args, err := isValidSignatureABI.Inputs.Pack(hash, s.Sig)
		require.NoErrorf(t, err, "%T.Inputs.Pack(hash, signature)", isValidSignatureABI)
		calldata := slices.Concat(isValidSignatureABI.ID, args)
		var value uint256.Int

		corruptions := map[string]func(){
			"none": func() {},
			"tampered byte": func() {
				mldsatest.TamperWith(t, calldata, "calldata")
			},
			"overwritten word": func() {
				i := rapid.IntRange(0, len(args)/32-1).Draw(t, "word index")
				w := uint256.NewInt(rapid.Uint64().Draw(t, "word")).Bytes32()
				copy(calldata[len(isValidSignatureABI.ID)+32*i:], w[:])
			},
			"truncated": func() {
				calldata = calldata[:rapid.IntRange(0, len(calldata)-1).Draw(t, "truncate")]
			},
			"extra bytes": func() {
				calldata = append(calldata, rapid.SliceOfN(rapid.Byte(), 1, -1).Draw(t, "extra")...)
			},
			"non-zero value": func() {
				value.SetUint64(mldsatest.NotEqual(t, rapid.Uint64(), 0, "value"))
			},
		}
		corruption := mldsatest.DrawAndCall(t, corruptions, "corruption")

		got, _, err := evm.Call(caller, qey, calldata, 30e6, &value)

		// CALLDATALOAD and CALLDATACOPY read zeros beyond the end of calldata,
		// so the reference is explicitly given the zeros that a Qey reads.
		padded := slices.Concat(calldata, make([]byte, 32+len(s.Sig)))
		want, _, wantErr := evm.Call(caller, ref, padded, 30e6, &value)

		if wantErr == nil {
			require.NoErrorf(t, err, "Qey isValidSignature(<%s>) error when reference succeeds", corruption)
			require.Equalf(t, want, got, "Qey isValidSignature(<%s>) compared to reference", corruption)
			return
		}
		mldsatest.RequireRevertEmpty(t, want, wantErr, "reference isValidSignature(<%s>)", corruption)
		if err == nil {
			mldsatest.RequireQeyRejectSig(t, got, err, "Qey isValidSignature(<%s>) when reference reverts", corruption)
		} else {
			mldsatest.RequireRevertEmpty(t, got, err, "Qey isValidSignature(<%s>) when reference reverts", corruption)
		}
	}
}
