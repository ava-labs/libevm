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

package ethapi

import (
	"errors"
	"math/big"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ava-labs/libevm/common"
	"github.com/ava-labs/libevm/consensus/beacon"
	"github.com/ava-labs/libevm/consensus/ethash"
	"github.com/ava-labs/libevm/core"
	"github.com/ava-labs/libevm/core/state"
	"github.com/ava-labs/libevm/core/types"
	"github.com/ava-labs/libevm/core/vm"
	"github.com/ava-labs/libevm/crypto"
	"github.com/ava-labs/libevm/ethdb/memorydb"
	"github.com/ava-labs/libevm/params"
	"github.com/ava-labs/libevm/rlp"
	"github.com/ava-labs/libevm/rpc"
	"github.com/ava-labs/libevm/trie"
)

func TestCallInterceptor(t *testing.T) {
	addr := common.Address{'f', 'o', 'o'}
	const returnBufSize = 17 // arbitrary

	var got []byte
	retErr := errors.New("intercepted!")
	intercept := WithCallResultInterceptor(func(r *core.ExecutionResult) error {
		got = slices.Clone(r.ReturnData)
		return retErr
	})

	api := NewBlockChainAPI(
		newTestBackend(
			t,
			0,
			&core.Genesis{
				Config: params.TestChainConfig,
				Alloc: types.GenesisAlloc{
					addr: types.Account{
						Code: []byte{
							byte(vm.PUSH1), returnBufSize,
							byte(vm.PUSH1), 0,
							byte(vm.RETURN),
						},
					},
				},
			},
			beacon.New(ethash.NewFaker()),
			func(i int, b *core.BlockGen) {
				b.SetPoS()
			},
		),
		WithDefaultCallOptions(intercept),
	)

	_, err := api.Call(t.Context(), TransactionArgs{To: &addr}, nil, nil, nil)
	assert.Equalf(t, retErr, err, "%T.Call() error propagated from CallResultInterceptor", api)
	assert.Lenf(t, got, returnBufSize, "%T.ReturnData received by CallResultInterceptor", &core.ExecutionResult{})
}

type clearLowBitOfFirstByte struct{}

func clearLowBit(h common.Hash) common.Hash {
	h[0] &^= 1
	return h
}

func (clearLowBitOfFirstByte) TransformStateKey(_ common.Address, key common.Hash) common.Hash {
	return clearLowBit(key)
}

func TestGetProofWithTransformedStateKeys(t *testing.T) {
	hooks := clearLowBitOfFirstByte{}
	state.TestOnlyClearRegisteredExtras()
	state.RegisterExtras(hooks)
	t.Cleanup(state.TestOnlyClearRegisteredExtras)

	var (
		addr      = common.Address{'s', 't', 'o', 'r', 'e'}
		noStorage = common.Address{'n', 'o', 'n', 'e'}
	)
	var (
		odd   = common.Hash{1, 'o', 'd', 'd'}
		even  = common.Hash{2, 'e', 'v', 'e', 'n'}
		empty = common.Hash{3, 'e', 'm', 'p', 't', 'y'}
	)
	require.NotEqual(t, odd, hooks.TransformStateKey(addr, odd), "test setup: key MUST be transformed")
	require.Equal(t, even, hooks.TransformStateKey(addr, even), "test setup: key MUST NOT be transformed")

	storage := map[common.Hash]common.Hash{
		odd:  common.BigToHash(big.NewInt(1)),
		even: common.BigToHash(big.NewInt(2)),
	}
	backend := newTestBackend(
		t,
		0,
		&core.Genesis{
			Config: params.TestChainConfig,
			Alloc: types.GenesisAlloc{
				addr: {
					Code:    []byte{byte(vm.STOP)},
					Storage: storage, // [core.Genesis] transforms the keys
				},
				noStorage: {Balance: big.NewInt(1)},
			},
		},
		beacon.New(ethash.NewFaker()),
		nil,
	)
	api := NewBlockChainAPI(backend)
	root := backend.chain.CurrentBlock().Root

	tests := []struct {
		name    string
		addr    common.Address
		key     string
		wantKey string
		wantVal *big.Int
	}{
		{
			name:    "odd_first_byte",
			addr:    addr,
			key:     odd.Hex(),
			wantKey: clearLowBit(odd).Hex(),
			wantVal: big.NewInt(1),
		},
		{
			name:    "even_first_byte",
			addr:    addr,
			key:     even.Hex(),
			wantKey: even.Hex(),
			wantVal: big.NewInt(2),
		},
		{
			name:    "empty_slot_odd_first_byte",
			addr:    addr,
			key:     empty.Hex(),
			wantKey: clearLowBit(empty).Hex(),
			wantVal: new(big.Int),
		},
		{
			name:    "short_key_quantity_encoding",
			addr:    addr,
			key:     "0x1",
			wantKey: "0x1",
			wantVal: new(big.Int),
		},
		{
			name:    "account_without_storage",
			addr:    noStorage,
			key:     odd.Hex(),
			wantKey: clearLowBit(odd).Hex(),
			wantVal: new(big.Int),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := api.GetProof(t.Context(), tt.addr, []string{tt.key}, rpc.BlockNumberOrHashWithNumber(rpc.LatestBlockNumber))
			require.NoErrorf(t, err, "%T.GetProof()", api)

			accountRLP := verifyProof(t, root, crypto.Keccak256(tt.addr.Bytes()), got.AccountProof)
			var account types.StateAccount
			require.NoError(t, rlp.DecodeBytes(accountRLP, &account), "rlp.DecodeBytes(proven account)")
			require.Equal(t, account.Root, got.StorageHash, "proven storage root")

			require.Len(t, got.StorageProof, 1, "storage proofs")
			sp := got.StorageProof[0]
			assert.Equal(t, tt.wantKey, sp.Key, "StorageResult.Key is the transformed key")
			assert.Zerof(t, tt.wantVal.Cmp(sp.Value.ToInt()), "StorageResult.Value: got %v; want %v", sp.Value, tt.wantVal)
			assert.NotNil(t, sp.Proof, "StorageResult.Proof MUST be non-nil to marshal as a JSON array")

			if account.Root == types.EmptyRootHash {
				assert.Empty(t, sp.Proof, "StorageResult.Proof with empty storage")
				return
			}
			// As an EIP-1186 verifier would: prove the value at the hash of
			// the returned key.
			path := crypto.Keccak256(common.HexToHash(sp.Key).Bytes())
			proven := new(big.Int)
			if valRLP := verifyProof(t, got.StorageHash, path, sp.Proof); len(valRLP) > 0 {
				var val []byte
				require.NoError(t, rlp.DecodeBytes(valRLP, &val), "rlp.DecodeBytes(proven value)")
				proven.SetBytes(val)
			}
			assert.Zerof(t, tt.wantVal.Cmp(proven), "value proven at keccak256(StorageResult.Key): got %v; want %v", proven, tt.wantVal)
		})
	}
}

func verifyProof(tb testing.TB, root common.Hash, key []byte, proof []string) []byte {
	tb.Helper()
	db := memorydb.New()
	for _, node := range proof {
		buf := common.FromHex(node)
		require.NoError(tb, db.Put(crypto.Keccak256(buf), buf), "memorydb.Put()")
	}
	val, err := trie.VerifyProof(root, key, db)
	require.NoErrorf(tb, err, "trie.VerifyProof(%v, %#x, ...)", root, key)
	return val
}
