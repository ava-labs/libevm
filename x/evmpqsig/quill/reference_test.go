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
	"encoding/hex"
	"slices"
	"strings"
	"testing"

	"github.com/arr4n/shed/testerr"
	"github.com/ethereum/go-ethereum/accounts/abi"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/vm"
	"github.com/holiman/uint256"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"pgregory.net/rapid"

	"github.com/ava-labs/libevm/x/evmpqsig/internal/mldsatest"

	_ "embed"
)

//go:generate solc-v0.8.39 --evm-version cancun --no-cbor-metadata --abi --bin --overwrite -o testdata testdata/QuillVerifierReference.sol

var (
	//go:embed testdata/QuillVerifierReference.abi
	referenceABIJSON string
	//go:embed testdata/QuillVerifierReference.bin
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

// deployReference deploys testdata/QuillVerifierReference.sol, the Solidity
// equivalent of a Quill Verifier.
func deployReference(t require.TestingT, evm *vm.EVM, pk *mldsa.PublicKey, context string, precompile common.Address) common.Address {
	args, err := referenceABI.Pack("", pk.Bytes(), []byte(context), precompile)
	require.NoErrorf(t, err, "%T.Pack(<constructor arguments>)", referenceABI)
	_, addr, err := create(evm, slices.Concat(referenceBin, args))
	require.NoError(t, err, "deploying testdata/QuillVerifierReference.sol")
	return addr
}

// TestQuillSolidityDifferential demonstrates that a Quill Verifier returns the
// same as the Solidity reference implementation, except that where the
// reference's ABI decoder reverts, a Quill Verifier MUST instead reject the
// signature.
func TestQuillSolidityDifferential(t *testing.T) {
	rapid.Check(t, quillSolidityDifferentialProp(t, deployInitCode))
}

func FuzzQuillSolidityDifferential(f *testing.F) {
	f.Fuzz(rapid.MakeFuzz(quillSolidityDifferentialProp(f, deployInitCode)))
}

func quillSolidityDifferentialProp(t require.TestingT, deploy deployFunc) func(*rapid.T) {
	evm := newEVM(t)

	return func(t *rapid.T) {
		snap := evm.StateDB.Snapshot()
		defer evm.StateDB.RevertToSnapshot(snap)

		hash, s := mldsatest.DrawSignedHash(t)
		quill := deploy(t, evm, s.SK.PublicKey(), s.Context, precompileAddr)
		ref := deployReference(t, evm, s.SK.PublicKey(), s.Context, precompileAddr)

		calldata := drawEquivalentEncoding(t, hash, s.Sig).calldata()
		var value uint256.Int

		corruptions := map[string]func(){
			"valid calldata": func() {},
			"tampered byte": func() {
				mldsatest.TamperWith(t, calldata, "calldata")
			},
			"overwritten word": func() {
				words := (len(calldata) - 4 + 31) / 32
				i := rapid.IntRange(0, words-1).Draw(t, "word index")
				w := uint256.NewInt(rapid.Uint64().Draw(t, "word")).Bytes32()
				copy(calldata[4+32*i:], w[:])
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

		const gas = 30e6

		var wantErr testerr.Want
		want, _, refErr := evm.Call(
			caller,
			ref,
			// CALLDATALOAD and CALLDATACOPY read zeros beyond the end of
			// calldata, so the reference is explicitly given the zeros that a
			// Quill Verifier might read.
			slices.Concat(calldata, make([]byte, 32+len(s.Sig))),
			gas,
			&value,
		)
		switch {
		case refErr == nil:
			// Identical behaviour is required.
		case value.IsZero() && bytes.HasPrefix(calldata, isValidSignatureABI.ID):
			// Where the reference's ABI decoder reverts, a Quill Verifier
			// instead rejects.
			want, wantErr = mldsatest.QuillRejectionReturnData(), nil
		default:
			want, wantErr = nil, testerr.Equals(vm.ErrExecutionReverted)
		}

		got, _, err := evm.Call(caller, quill, calldata, gas, &value)
		assert.Equalf(t, want, got, "isValidSignature(<%s>) compared to QuillVerifierReference", corruption)
		if diff := testerr.Diff(err, wantErr); diff != "" {
			t.Errorf("isValidSignature(<%s>) %s", corruption, diff)
		}
	}
}
