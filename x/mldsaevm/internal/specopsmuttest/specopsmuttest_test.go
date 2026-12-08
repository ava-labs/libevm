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
	"flag"
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"
	"pgregory.net/rapid"

	. "github.com/arr4n/specops" //lint:ignore ST1001 SpecOps DSL is designed to be dot-imported

	"github.com/ava-labs/libevm/x/mldsaevm/internal/specopsmut"
	"github.com/ava-labs/libevm/x/mldsaevm/internal/specopsmuttest"
)

var _ rapid.TB = specopsmuttest.TB(nil)

func code() Code {
	return Code{
		Fn(MSTORE, PUSH0, Fn(EQ, CALLVALUE, PUSH(42))),
		Fn(RETURN, PUSH0, PUSH(32)),
	}
}

// errorRecorder is a [testing.TB] that records, instead of reporting, calls to
// Errorf.
type errorRecorder struct {
	*testing.T
	mu     sync.Mutex
	errors []string
}

func (r *errorRecorder) Errorf(format string, args ...any) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.errors = append(r.errors, fmt.Sprintf(format, args...))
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
		name       string
		test       func(specopsmuttest.TB, []byte)
		want       specopsmuttest.Status
		wantErrors bool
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
			name:       "always passes",
			test:       func(specopsmuttest.TB, []byte) {},
			want:       specopsmuttest.Survived,
			wantErrors: true,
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
			rec := &errorRecorder{T: t}
			results := specopsmuttest.Test(rec, ref, func(tb specopsmuttest.TB, m specopsmuttest.Mutant) {
				mutant, err := m.Apply(ref)
				require.NoErrorf(t, err, "%v.Apply(<reference>)", m)
				bc, err := mutant.Compile()
				require.NoErrorf(t, err, "%v.Apply(<reference>).Compile()", m)
				tt.test(tb, bc)
			})
			requireStatuses(t, results, tt.want)
			require.Equalf(t, tt.wantErrors, len(rec.errors) > 0, "%T.Errorf() called; got %q", t, rec.errors)
		})
	}

	t.Run("apply to different structure", func(t *testing.T) {
		rec := &errorRecorder{T: t}
		other := Code{Raw{0}, Raw{1}, Raw{2}, Raw{3}}
		results := specopsmuttest.Test(rec, ref, func(tb specopsmuttest.TB, m specopsmuttest.Mutant) {
			_, err := m.Apply(other)
			tb.Errorf("%v.Apply(<different structure>) returned %v; MUST end test", m, err)
		})
		requireStatuses(t, results, specopsmuttest.ApplyFailed)
		require.NotEmptyf(t, rec.errors, "%T.Errorf() calls", t)
	})
}

func requireStatuses(t *testing.T, results []specopsmuttest.Result, want specopsmuttest.Status) {
	t.Helper()
	var tested int
	for _, r := range results {
		switch r.Status {
		case specopsmuttest.NotViable, specopsmuttest.Equivalent, specopsmuttest.Duplicate:
			continue
		}
		tested++
		require.Equalf(t, want, r.Status, "%v", r.Mutant)
	}
	require.NotZero(t, tested, "tested mutants")
}

func TestTestTolerances(t *testing.T) {
	t.Setenv(specopsmuttest.EnvVar, "1")

	const (
		eqReason     = "EQ → LT"
		unusedReason = "CALLVALUE → SUB"
	)
	withTolerance := func(tol specopsmut.Tolerance) Code {
		return Code{
			Fn(MSTORE,
				PUSH0,
				Fn(
					specopsmut.Tolerate(EQ, specopsmut.Tolerance{Match: specopsmut.ReplacedBy(LT), Reason: eqReason}),
					Fn(ADD, specopsmut.Tolerate(CALLVALUE, tol), PUSH(1)),
					PUSH(42),
				),
			),
			Fn(RETURN, PUSH0, PUSH(32)),
		}
	}

	tests := []struct {
		name       string
		tolerance  specopsmut.Tolerance
		wantErrors []string
	}{
		{
			name:       "all used",
			tolerance:  specopsmut.Tolerance{Match: specopsmut.ReplacedBy(specopsmut.Any()), Reason: "anything"},
			wantErrors: nil,
		},
		{
			name:       "unused",
			tolerance:  specopsmut.Tolerance{Match: specopsmut.ReplacedBy(SUB), Reason: unusedReason},
			wantErrors: []string{unusedReason, "didn't tolerate"},
		},
		{
			name:       "empty reason",
			tolerance:  specopsmut.Tolerance{Match: specopsmut.ReplacedBy(specopsmut.Any())},
			wantErrors: []string{"empty Reason"},
		},
		{
			name:       "nil matcher",
			tolerance:  specopsmut.Tolerance{Reason: "x"},
			wantErrors: []string{"nil Matcher"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ref := withTolerance(tt.tolerance)
			rec := &errorRecorder{T: t}
			results := specopsmuttest.Test(rec, ref, func(tb specopsmuttest.TB, m specopsmuttest.Mutant) {
				if _, ok := m.Tolerance(); !ok {
					tb.FailNow()
				}
			})

			var tolerated []string
			for _, r := range results {
				if r.Status == specopsmuttest.Tolerated {
					tolerated = append(tolerated, r.Tolerance.Reason)
				}
			}
			require.Containsf(t, tolerated, eqReason, "%T.Tolerance.Reason of %s results", specopsmuttest.Result{}, specopsmuttest.Tolerated)

			errs := strings.Join(rec.errors, "\n")
			if len(tt.wantErrors) == 0 {
				require.Emptyf(t, rec.errors, "%T.Errorf() calls", t)
			}
			for _, want := range tt.wantErrors {
				require.Containsf(t, errs, want, "%T.Errorf() calls", t)
			}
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
