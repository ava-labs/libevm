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

package mut_test

import (
	"fmt"
	"testing"

	"github.com/arr4n/specops/types"
	"github.com/stretchr/testify/require"

	. "github.com/arr4n/specops" //lint:ignore ST1001 SpecOps DSL is designed to be dot-imported

	"github.com/ava-labs/libevm/x/mldsaevm/internal/mut"
)

// splicer is a minimal [mut.Splicer].
type splicer []types.Bytecoder

var (
	_ mut.Splicer          = splicer{}
	_ types.BytecodeHolder = splicer{}
)

func (s splicer) Splice() []types.Bytecoder     { return s }
func (s splicer) Bytecoders() []types.Bytecoder { return s.Splice() }
func (s splicer) Bytecode() ([]byte, error)     { return nil, fmt.Errorf("call to %T.Bytecode()", s) }

func TestSplice(t *testing.T) {
	tests := []struct {
		name      string
		got, want Code
	}{
		{
			name: "outside Fn in written order",
			got:  Code{splicer{CALLVALUE, CALLDATASIZE}, ADD},
			want: Code{CALLVALUE, CALLDATASIZE, ADD},
		},
		{
			name: "inside Fn reversed individually",
			got:  Code{mut.Fn(SUB, splicer{CALLVALUE, CALLDATASIZE})},
			want: Code{Fn(SUB, CALLVALUE, CALLDATASIZE)},
		},
		{
			name: "splicing operator and first operand",
			got:  Code{mut.Fn(splicer{SUB, CALLVALUE}, CALLDATASIZE)},
			want: Code{Fn(SUB, CALLVALUE, CALLDATASIZE)},
		},
		{
			name: "recursive",
			got:  Code{mut.Fn(splicer{CALLDATACOPY, splicer{PUSH0, splicer{PUSH(1)}}}, PUSH(2))},
			want: Code{Fn(CALLDATACOPY, PUSH0, PUSH(1), PUSH(2))},
		},
		{
			name: "no splicers",
			got:  Code{mut.Fn(SUB, CALLVALUE, Fn(ADD, PUSH(1), CODESIZE))},
			want: Code{Fn(SUB, CALLVALUE, Fn(ADD, PUSH(1), CODESIZE))},
		},
		{
			name: "nested Fn is a single argument",
			got:  Code{mut.Fn(SUB, mut.Fn(splicer{ADD, PUSH(1)}, CODESIZE), CALLVALUE)},
			want: Code{Fn(SUB, Fn(ADD, PUSH(1), CODESIZE), CALLVALUE)},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			want, err := tt.want.Compile()
			require.NoError(t, err, "Compile() of plain Code")
			got, err := tt.got.Compile()
			require.NoError(t, err, "Compile() of spliced Code")
			require.Equal(t, want, got, "Compile() of spliced vs plain Code")
		})
	}
}
