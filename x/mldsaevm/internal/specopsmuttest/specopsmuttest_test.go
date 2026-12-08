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

package specopsmuttest_test

import (
	"bytes"
	"flag"
	"testing"

	"github.com/stretchr/testify/require"
	"pgregory.net/rapid"

	. "github.com/arr4n/specops" //lint:ignore ST1001 SpecOps DSL is designed to be dot-imported

	"github.com/ava-labs/libevm/x/mldsaevm/internal/specopsmuttest"
)

func code() Code {
	return Code{
		Fn(MSTORE, PUSH0, Fn(EQ, CALLVALUE, PUSH(42))),
		Fn(RETURN, PUSH0, PUSH(32)),
	}
}

func TestMutants(t *testing.T) {
	ref := code()
	orig, err := ref.Compile()
	require.NoError(t, err, "Compile() reference")

	var changes []string
	for _, m := range specopsmuttest.Mutants(ref) {
		changes = append(changes, m.Change)
		mutant, err := m.Apply(ref)
		require.NoErrorf(t, err, "%v.Apply(<reference>)", m)

		got, err := ref.Compile()
		require.NoError(t, err, "Compile() reference after Apply()")
		require.Equalf(t, orig, got, "reference bytecode after %v.Apply(); MUST NOT be modified", m)

		if bc, err := mutant.Compile(); err == nil {
			require.Falsef(t, bytes.Equal(orig, bc), "%v compiles to the reference bytecode", m)
		}
	}

	for _, want := range []string{
		"EQ → LT",
		"CALLVALUE → CALLDATASIZE",
		"PUSH(0x2a) → +1",
		"RETURN → REVERT",
	} {
		require.Containsf(t, changes, want, "%T.Change values", specopsmuttest.Mutant{})
	}
	require.NotContainsf(t, changes, "swap PUSH(0x2a) ↔ CALLVALUE", "%T.Change values; swapping commutative operands is an equivalent mutation", specopsmuttest.Mutant{})
}

func TestTest(t *testing.T) {
	t.Setenv(specopsmuttest.EnvVar, "1")
	// Every killed mutant would otherwise write a fail file and be minimised.
	setFlag(t, "rapid.nofailfile", "true")
	setFlag(t, "rapid.shrinktime", "1ns")

	ref := code()
	orig, err := ref.Compile()
	require.NoError(t, err, "Compile() reference")

	tests := []struct {
		name string
		test func(specopsmuttest.TB, []byte)
		want specopsmuttest.Status
	}{
		{
			name: "require",
			test: func(t specopsmuttest.TB, got []byte) {
				require.Equal(t, orig, got)
			},
			want: specopsmuttest.Killed,
		},
		{
			name: "rapid",
			test: func(t specopsmuttest.TB, got []byte) {
				rapid.Check(t, func(t *rapid.T) {
					require.Equal(t, orig, got)
				})
			},
			want: specopsmuttest.Killed,
		},
		{
			name: "FailNow stops test",
			test: func(t specopsmuttest.TB, got []byte) {
				t.FailNow()
				panic("unreachable")
			},
			want: specopsmuttest.Killed,
		},
		{
			name: "panic",
			test: func(specopsmuttest.TB, []byte) {
				panic("boom")
			},
			want: specopsmuttest.Killed,
		},
		{
			name: "always passes",
			test: func(specopsmuttest.TB, []byte) {},
			want: specopsmuttest.Survived,
		},
		{
			name: "skip",
			test: func(t specopsmuttest.TB, _ []byte) {
				t.SkipNow()
			},
			want: specopsmuttest.Skipped,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			results := specopsmuttest.Test(t, ref, func(tb specopsmuttest.TB, m specopsmuttest.Mutant) {
				mutant, err := m.Apply(ref)
				require.NoErrorf(t, err, "%v.Apply(<reference>)", m)
				bc, err := mutant.Compile()
				require.NoErrorf(t, err, "%v.Apply(<reference>).Compile()", m)
				tt.test(tb, bc)
			})

			var tested int
			for _, r := range results {
				switch r.Status {
				case specopsmuttest.NotViable, specopsmuttest.Equivalent, specopsmuttest.Duplicate:
					continue
				}
				tested++
				require.Equalf(t, tt.want, r.Status, "%v", r.Mutant)
			}
			require.NotZero(t, tested, "tested mutants")
		})
	}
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
