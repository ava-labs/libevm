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

package specopsmut_test

import (
	"bytes"
	"testing"

	"github.com/arr4n/specops/types"
	"github.com/holiman/uint256"
	"github.com/stretchr/testify/require"

	. "github.com/arr4n/specops" //lint:ignore ST1001 SpecOps DSL is designed to be dot-imported

	"github.com/ava-labs/libevm/x/mldsaevm/internal/specopsmut"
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
	for _, m := range specopsmut.Mutants(ref) {
		changes = append(changes, m.Change.String())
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
		"PUSH(0x2a) → PUSH(0x2b)",
		"RETURN → REVERT",
	} {
		require.Containsf(t, changes, want, "%T.Change values", specopsmut.Mutant{})
	}
	require.NotContainsf(t, changes, "swap PUSH(0x2a) ↔ CALLVALUE", "%T.Change values; swapping commutative operands is an equivalent mutation", specopsmut.Mutant{})
}

func TestApplyStructureMismatch(t *testing.T) {
	ref := annotated()
	mismatched := relabel(ref)
	for _, m := range specopsmut.Mutants(ref) {
		parent := ref
		var inAnnotation bool
		for _, i := range m.Path {
			if _, ok := parent[i].(Code); !ok {
				inAnnotation = true
			}
			parent = parent[i].(types.BytecodeHolder).Bytecoders()
		}
		if inAnnotation {
			continue // relabel() can't rebuild annotations
		}
		changed := []int{m.Index}
		if _, ok := m.Change.(specopsmut.Swap); ok {
			changed = append(changed, m.Index+1)
		}
		var leaf bool
		for _, i := range changed {
			if _, ok := parent[i].(types.BytecodeHolder); !ok {
				leaf = true
			}
		}
		if !leaf {
			continue // relabel() doesn't change nesting types
		}

		_, err := m.Apply(mismatched)
		require.Errorf(t, err, "%v.Apply(<same nesting, different element types>)", m)
	}
}

// relabel returns a copy of c with the same nesting but every other element
// replaced with a Raw.
func relabel(c Code) Code {
	out := make(Code, len(c))
	for i, bc := range c {
		switch bc := bc.(type) {
		case Code:
			out[i] = relabel(bc)
		case types.BytecodeHolder:
			out[i] = bc // annotations, with unexported types, can't be rebuilt
		default:
			out[i] = Raw{0}
		}
	}
	return out
}

// annotated returns Code with every kind of annotation.
func annotated() Code {
	return Code{
		specopsmut.ToleratePermute("permute",
			Fn(MSTORE, PUSH(0), CALLVALUE),
			Fn(MSTORE, PUSH(32), CALLDATASIZE),
		),
		Fn(RETURN,
			specopsmut.Tolerate(PUSH(2), specopsmut.Tolerance{
				Match:  specopsmut.ReplacedBy(PUSH(3)),
				Reason: "plus one",
			}),
			Fn(
				specopsmut.Tolerate(ADD,
					specopsmut.Tolerance{Match: specopsmut.ReplacedBy(SUB, MUL), Reason: "sub or mul"},
					specopsmut.Tolerance{Match: specopsmut.Swapped(), Reason: "swap"},
				),
				Fn(MLOAD, PUSH(64)),
				specopsmut.Tolerate(Fn(ISZERO, CODESIZE), specopsmut.Tolerance{
					Match:  specopsmut.ReplacedBy(specopsmut.Any()),
					Reason: "anything within",
				}),
			),
		),
	}
}

func TestAnnotationsCompileIdentically(t *testing.T) {
	plain := Code{
		Code{
			Fn(MSTORE, PUSH(0), CALLVALUE),
			Fn(MSTORE, PUSH(32), CALLDATASIZE),
		},
		Fn(RETURN,
			PUSH(2),
			Fn(ADD, Fn(MLOAD, PUSH(64)), Fn(ISZERO, CODESIZE)),
		),
	}
	want, err := plain.Compile()
	require.NoError(t, err, "Compile() without annotations")
	got, err := annotated().Compile()
	require.NoError(t, err, "Compile() with annotations")
	require.Equal(t, want, got, "Compile() with and without annotations")
}

func TestTolerances(t *testing.T) {
	ref := annotated()
	declared := make(map[*specopsmut.Tolerance]bool)
	for _, tol := range specopsmut.Tolerances(ref) {
		declared[tol] = true
	}
	require.Lenf(t, declared, 5, "specopsmut.Tolerances(...)")

	got := make(map[string][]string)
	for _, m := range specopsmut.Mutants(ref) {
		reason := ""
		if tol, ok := m.Tolerance(); ok {
			require.Truef(t, declared[tol], "%v.Tolerance() returned %T not in specopsmut.Tolerances()", m, tol)
			reason = tol.Reason
		}
		got[m.Change.String()] = append(got[m.Change.String()], reason)
	}

	for change, want := range map[string]string{
		"swap {CALLVALUE, PUSH(0x0), MSTORE} ↔ {CALLDATASIZE, PUSH(0x20), MSTORE}": "permute",
		"CALLVALUE → GAS":                "", // group tolerance only applies to swaps within it
		"PUSH(0x2) → PUSH(0x3)":          "plus one",
		"PUSH(0x2) → PUSH(0x1)":          "",
		"ADD → SUB":                      "sub or mul",
		"ADD → MUL":                      "sub or mul",
		"ADD → DIV":                      "",
		"swap {PUSH(0x40), MLOAD} ↔ ADD": "swap",
		"CODESIZE → GAS":                 "anything within",
		"ISZERO → <removed>":             "anything within",
		"MLOAD → CALLDATALOAD":           "",
	} {
		require.Equalf(t, []string{want}, got[change], "%T.Reason of %q", specopsmut.Tolerance{}, change)
	}
}

func TestReplacedBy(t *testing.T) {
	tests := []struct {
		name   string
		match  specopsmut.Matcher
		change specopsmut.Change
		want   bool
	}{
		{
			name:   "push value regardless of type",
			match:  specopsmut.ReplacedBy(PUSH(1)),
			change: specopsmut.Replacement{From: PUSH0, To: PUSH(*uint256.NewInt(1))},
			want:   true,
		},
		{
			name:   "PUSH0 by value",
			match:  specopsmut.ReplacedBy(PUSH0),
			change: specopsmut.Replacement{From: PUSH(1), To: PUSH(*uint256.NewInt(0))},
			want:   true,
		},
		{
			name:   "different push value",
			match:  specopsmut.ReplacedBy(PUSH(1)),
			change: specopsmut.Replacement{From: PUSH0, To: PUSH(2)},
			want:   false,
		},
		{
			name:   "same tag",
			match:  specopsmut.ReplacedBy(PUSH(Label("x"))),
			change: specopsmut.Replacement{From: PUSH(Label("y")), To: PUSH(Label("x"))},
			want:   true,
		},
		{
			name:   "tag kinds are irrelevant",
			match:  specopsmut.ReplacedBy(PUSH(JUMPDEST("x"))),
			change: specopsmut.Replacement{From: PUSH(Label("y")), To: PUSH(Label("x"))},
			want:   true,
		},
		{
			name:   "different tag",
			match:  specopsmut.ReplacedBy(PUSH(Label("x"))),
			change: specopsmut.Replacement{From: PUSH(Label("x")), To: PUSH(Label("y"))},
			want:   false,
		},
		{
			name:   "removal",
			match:  specopsmut.ReplacedBy(Code{}),
			change: specopsmut.Replacement{From: ISZERO, To: Code{}},
			want:   true,
		},
		{
			name:   "any replacement",
			match:  specopsmut.ReplacedBy(specopsmut.Any()),
			change: specopsmut.Replacement{From: ADD, To: SUB},
			want:   true,
		},
		{
			name:   "not a swap",
			match:  specopsmut.ReplacedBy(specopsmut.Any()),
			change: specopsmut.Swap{First: ADD, Second: SUB},
			want:   false,
		},
		{
			name:   "nothing specified",
			match:  specopsmut.ReplacedBy(),
			change: specopsmut.Replacement{From: ADD, To: SUB},
			want:   false,
		},
		{
			name:   "Any among others",
			match:  specopsmut.ReplacedBy(MUL, specopsmut.Any()),
			change: specopsmut.Replacement{From: ADD, To: SUB},
			want:   true,
		},
		{
			name:   "swap",
			match:  specopsmut.Swapped(),
			change: specopsmut.Swap{First: ADD, Second: SUB},
			want:   true,
		},
		{
			name:   "not a replacement",
			match:  specopsmut.Swapped(),
			change: specopsmut.Replacement{From: ADD, To: SUB},
			want:   false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.Equalf(t, tt.want, tt.match.Matches(tt.change), "%T.Matches(%v)", tt.match, tt.change)
		})
	}
}

func TestAnyDoesNotCompile(t *testing.T) {
	_, err := Code{specopsmut.Any()}.Compile()
	require.Errorf(t, err, "%T{specopsmut.Any()}.Compile()", Code{})
}
