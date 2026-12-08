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
	"flag"
	"testing"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/vm"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/stretchr/testify/require"
	"pgregory.net/rapid"

	"github.com/ava-labs/libevm/x/mldsaevm/internal/mldsatest"
	"github.com/ava-labs/libevm/x/mldsaevm/internal/paramset"
	"github.com/ava-labs/libevm/x/mldsaevm/internal/specopsmuttest"
)

var _ rapid.TB = specopsmuttest.TB(nil)

// deployMutant returns a deployFunc that deploys the runtime code, as mutated
// by m, without running the constructor.
func deployMutant(m specopsmuttest.Mutant) deployFunc {
	return func(t require.TestingT, evm *vm.EVM, pk *mldsa.PublicKey, precompile common.Address) common.Address {
		rt, err := runtimeCode(pk, precompile)
		require.NoErrorf(t, err, "runtimeCode(%s public key, ...)", pk.Parameters())
		mutant, err := m.Apply(rt)
		require.NoErrorf(t, err, "%v.Apply(<runtime code>)", m)
		code, err := mutant.Compile()
		require.NoErrorf(t, err, "%v.Apply(<runtime code>).Compile()", m)

		addr := common.BytesToAddress(crypto.Keccak256(code))
		evm.StateDB.CreateAccount(addr)
		evm.StateDB.SetCode(addr, code)
		return addr
	}
}

func TestMutations(t *testing.T) {
	// Every killed mutant would otherwise write a fail file and be minimised.
	setFlag(t, "rapid.nofailfile", "true")
	setFlag(t, "rapid.shrinktime", "1ns")

	sk := mldsatest.MustKey(t, paramset.All()[0])
	ref, err := runtimeCode(sk.PublicKey(), precompileAddr)
	require.NoError(t, err, "runtimeCode(...)")

	results := specopsmuttest.Test(t, ref, func(t specopsmuttest.TB, m specopsmuttest.Mutant) {
		// Ordered from cheapest to most expensive for faster killing.
		deploy := deployMutant(m)
		testQeyWrongSelector(t, deploy)
		testQeyMissingPrecompile(t, deploy)
		rapid.Check(t, qeyNonZeroValueProp(t, deploy))
		rapid.Check(t, qeyProp(t, deploy))
		rapid.Check(t, qeyTrailingBytesProp(t, deploy))
	})

	counts := make(map[specopsmuttest.Status]int)
	for _, r := range results {
		counts[r.Status]++
		switch r.Status {
		case specopsmuttest.Survived:
			t.Errorf("%s %v", r.Status, r.Mutant)
		case specopsmuttest.ApplyFailed:
			t.Errorf("%s (harness bug) %v\n%s", r.Status, r.Mutant, r.Output)
		}
	}
	t.Logf("%d mutants: %v", len(results), counts)
}

func setFlag(t *testing.T, name, value string) {
	t.Helper()
	f := flag.Lookup(name)
	require.NotNilf(t, f, "flag.Lookup(%q)", name)
	old := f.Value.String()
	require.NoErrorf(t, flag.Set(name, value), "flag.Set(%q, %q)", name, value)
	t.Cleanup(func() {
		require.NoErrorf(t, flag.Set(name, old), "flag.Set(%q, %q)", name, old)
	})
}
