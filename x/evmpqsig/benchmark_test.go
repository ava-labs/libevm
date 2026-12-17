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
	"crypto/mldsa"
	"fmt"
	"math/big"
	"slices"
	"strings"
	"testing"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/vm"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/crypto/bn256"
	"github.com/stretchr/testify/require"

	"github.com/ava-labs/libevm/x/evmpqsig/internal/mldsatest"
	"github.com/ava-labs/libevm/x/evmpqsig/internal/paramset"

	. "github.com/ava-labs/libevm/x/evmpqsig"
)

// benchmarkRun benchmarks p.Run(input), reporting the throughput of gas if p
// is priced.
func benchmarkRun(b *testing.B, p vm.PrecompiledContract, input, want []byte) {
	b.Helper()
	got, err := p.Run(input)
	require.NoErrorf(b, err, "%T.Run(...)", p)
	if want != nil {
		// Otherwise the benchmark may measure an early exit.
		require.Equalf(b, want, got, "%T.Run(...)", p)
	}

	b.ReportAllocs()
	for b.Loop() {
		p.Run(input)
	}
	if gas := p.RequiredGas(input); gas > 0 {
		b.ReportMetric(float64(gas)*float64(b.N)/b.Elapsed().Seconds()/1e6, "Mgas/s")
	}
}

func BenchmarkPrecompile(b *testing.B) {
	const maxContextLength = 255

	for _, params := range paramset.All() {
		sk := mldsatest.MustKey(b, params)

		for _, ctxLen := range []int{0, maxContextLength} {
			for _, msgLen := range []int{0, 32, 1 << 10, 1 << 16} {
				ctx := strings.Repeat("c", ctxLen)
				msg := make([]byte, msgLen)
				sig, err := sk.Sign(nil, msg, &mldsa.Options{Context: ctx})
				require.NoErrorf(b, err, "%T.Sign(...)", sk)
				input, err := Input[MLDSA](sk.PublicKey(), sig, ctx, msg)
				require.NoError(b, err, "Input(...)")

				name := fmt.Sprintf("%s/context=%d/message=%d", params, ctxLen, msgLen)
				b.Run(name, func(b *testing.B) {
					benchmarkRun(b, MLDSAPrecompile{}, input, []byte{31: 1})
				})
			}
		}
	}
}

// BenchmarkReferencePrecompiles benchmarks priced precompiles against which
// [MLDSAPrecompile] can be priced.
func BenchmarkReferencePrecompiles(b *testing.B) {
	type bench struct {
		name        string
		addr        byte
		input, want []byte
	}
	ecIn, ecWant := ecrecoverInput(b)
	benches := []bench{{"ecrecover", 0x01, ecIn, ecWant}}
	for _, pairs := range []int{2, 4} {
		benches = append(benches, bench{fmt.Sprintf("bn256Pairing/pairs=%d", pairs), 0x08, bn256PairingInput(pairs), nil})
	}

	for _, bm := range benches {
		b.Run(bm.name, func(b *testing.B) {
			p := vm.PrecompiledContractsCancun[common.BytesToAddress([]byte{bm.addr})]
			benchmarkRun(b, p, bm.input, bm.want)
		})
	}
}

// ecrecoverInput returns input and the expected output, as ecrecover returns
// empty output instead of an error for invalid input.
func ecrecoverInput(b *testing.B) (input, want []byte) {
	b.Helper()
	key, err := crypto.ToECDSA(common.LeftPadBytes([]byte{1}, 32))
	require.NoError(b, err, "crypto.ToECDSA(...)")
	hash := crypto.Keccak256([]byte("ecrecover"))
	sig, err := crypto.Sign(hash, key)
	require.NoError(b, err, "crypto.Sign(...)")

	r, s, v := sig[:32], sig[32:64], sig[64]+27
	input = slices.Concat(hash, common.LeftPadBytes([]byte{v}, 32), r, s)
	return input, common.LeftPadBytes(crypto.PubkeyToAddress(key.PublicKey).Bytes(), 32)
}

func bn256PairingInput(pairs int) []byte {
	var in []byte
	for i := range pairs {
		k := big.NewInt(int64(i + 1))
		in = append(in, new(bn256.G1).ScalarBaseMult(k).Marshal()...)
		in = append(in, new(bn256.G2).ScalarBaseMult(k).Marshal()...)
	}
	return in
}
