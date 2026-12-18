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

package evmpqsig_test

import (
	"encoding/hex"
	"math/big"
	"slices"
	"strings"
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

	"github.com/ava-labs/libevm/x/evmpqsig/internal/mldsatest"
	"github.com/ava-labs/libevm/x/evmpqsig/internal/paramset"

	. "github.com/ava-labs/libevm/x/evmpqsig"

	_ "embed"
)

//go:generate solc-v0.8.39 --evm-version cancun --no-cbor-metadata --abi --bin --overwrite -o testdata testdata/MLDSAInput.sol

var (
	//go:embed testdata/MLDSAInput.abi
	solInputABIJSON string
	//go:embed testdata/MLDSAInput.bin
	solInputBinHex string
)

// solInput is a deployment of testdata/MLDSAInput.sol, which exposes
// MLDSA.input() from MLDSA.sol.
type solInput struct {
	evm  *vm.EVM
	abi  abi.ABI
	addr common.Address
}

func newSolInput(t *testing.T) *solInput {
	t.Helper()
	sdb, err := state.New(common.Hash{}, state.NewDatabase(rawdb.NewMemoryDatabase()), nil)
	require.NoError(t, err, "state.New(...)")
	block := vm.BlockContext{
		BlockNumber: common.Big0,
		Random:      &common.Hash{},
		BaseFee:     common.Big0,
		CanTransfer: func(vm.StateDB, common.Address, *uint256.Int) bool { return true },
		Transfer:    func(vm.StateDB, common.Address, common.Address, *uint256.Int) {},
	}
	evm := vm.NewEVM(block, vm.TxContext{}, sdb, params.MergedTestChainConfig, vm.Config{})

	parsed, err := abi.JSON(strings.NewReader(solInputABIJSON))
	require.NoError(t, err, "abi.JSON(<MLDSAInput ABI>)")
	bin, err := hex.DecodeString(strings.TrimSpace(solInputBinHex))
	require.NoError(t, err, "hex.DecodeString(<MLDSAInput bytecode>)")

	deployer := vm.AccountRef(common.BytesToAddress([]byte("deployer")))
	_, addr, _, err := evm.Create(deployer, bin, 30e6, uint256.NewInt(0))
	require.NoError(t, err, "deploying MLDSAInput")
	return &solInput{evm, parsed, addr}
}

// call returns the result of MLDSA.input(), or the error, including the revert
// data, if it reverts.
func (s *solInput) call(t require.TestingT, pk []byte, context string, sig, msg []byte) ([]byte, []byte, error) {
	data, err := s.abi.Pack("input", pk, context, sig, msg)
	require.NoErrorf(t, err, "%T.Pack(\"input\", ...)", s.abi)
	caller := vm.AccountRef(common.BytesToAddress([]byte("caller")))
	ret, _, err := s.evm.StaticCall(caller, s.addr, data, 30e6)
	if err != nil {
		return nil, ret, err
	}
	out, err := s.abi.Unpack("input", ret)
	require.NoErrorf(t, err, "%T.Unpack(\"input\", ...)", s.abi)
	return out[0].([]byte), nil, nil
}

func TestSolidityInput(t *testing.T) {
	sol := newSolInput(t)

	rapid.Check(t, func(t *rapid.T) {
		s := mldsatest.DrawSigned(t, rapid.SliceOf(rapid.Byte()))
		pk := s.SK.PublicKey().Bytes()

		got, _, err := sol.call(t, pk, s.Context, s.Sig, s.Msg)
		require.NoError(t, err, "MLDSA.input(<valid arguments>)")
		want, err := Input[MLDSA](s.SK.PublicKey(), s.Sig, s.Context, s.Msg)
		require.NoErrorf(t, err, "Input(%s public key, ...)", s.Params())
		require.Equal(t, want, got, "MLDSA.input() vs Input()")

		// A signature of the wrong length is passed through to the precompile,
		// which rejects it.
		var sig []byte
		if rapid.Bool().Draw(t, "extend signature") {
			sig = slices.Concat(s.Sig, rapid.SliceOfN(rapid.Byte(), 1, -1).Draw(t, "extra signature bytes"))
		} else {
			sig = s.Sig[:rapid.IntRange(0, len(s.Sig)-1).Draw(t, "truncate signature")]
		}
		got, _, err = sol.call(t, pk, s.Context, sig, s.Msg)
		require.NoError(t, err, "MLDSA.input(<wrong-length signature>)")
		got, err = MLDSAPrecompile{}.Run(got)
		mldsatest.RequirePrecompileRejectSig(t, got, err, "%T.Run(MLDSA.input(<wrong-length signature>))", MLDSAPrecompile{})
	})
}

func TestSolidityInputReverts(t *testing.T) {
	sol := newSolInput(t)
	params := paramset.All()[0]
	pk := mldsatest.MustKey(t, params).PublicKey().Bytes()
	sig := make([]byte, params.SignatureSize())

	tests := []struct {
		name    string
		pk      []byte
		context string
		wantErr string
		wantArg int
	}{
		{
			name:    "unsupported public-key length",
			pk:      pk[:len(pk)-1],
			wantErr: "UnsupportedPublicKeyLength",
			wantArg: len(pk) - 1,
		},
		{
			name:    "context too long",
			pk:      pk,
			context: strings.Repeat("x", 256),
			wantErr: "ContextTooLong",
			wantArg: 256,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, revert, err := sol.call(t, tt.pk, tt.context, sig, nil)
			require.ErrorIs(t, err, vm.ErrExecutionReverted, "MLDSA.input(...)")

			e := sol.abi.Errors[tt.wantErr]
			require.Equalf(t, e.ID[:4], revert[:4], "revert selector; want %s", tt.wantErr)
			args, err := e.Inputs.Unpack(revert[4:])
			require.NoErrorf(t, err, "%T.Inputs.Unpack(<revert data>)", e)
			require.Equalf(t, uint64(tt.wantArg), args[0].(*big.Int).Uint64(), "%s argument", tt.wantErr)
		})
	}
}
