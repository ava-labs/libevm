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

package mldsatest

import (
	"errors"
	"testing"

	"github.com/ethereum/go-ethereum/core/vm"
	"github.com/stretchr/testify/require"
)

type recorder struct{ failed bool }

func (r *recorder) Errorf(string, ...any) { r.failed = true }
func (r *recorder) FailNow()              {}

func TestRequireResult(t *testing.T) {
	tests := []struct {
		name     string
		ret      []byte
		err      error
		want     Result
		wantFail bool
	}{
		{
			name: "equal",
			ret:  []byte{1},
			err:  vm.ErrExecutionReverted,
			want: Result{Ret: []byte{1}, Err: vm.ErrExecutionReverted},
		},
		{
			name: "nil and empty return data",
			ret:  []byte{},
			want: Result{},
		},
		{
			name:     "different return data",
			ret:      []byte{1},
			err:      vm.ErrExecutionReverted,
			want:     Result{Err: vm.ErrExecutionReverted},
			wantFail: true,
		},
		{
			name:     "missing error",
			want:     Result{Err: vm.ErrExecutionReverted},
			wantFail: true,
		},
		{
			name:     "error with same message",
			err:      errors.New(vm.ErrExecutionReverted.Error()),
			want:     Result{Err: vm.ErrExecutionReverted},
			wantFail: true,
		},
		{
			name:     "wrapped error",
			err:      errors.Join(vm.ErrExecutionReverted),
			want:     Result{Err: vm.ErrExecutionReverted},
			wantFail: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := new(recorder)
			RequireResult(rec, tt.ret, tt.err, tt.want)
			require.Equalf(t, tt.wantFail, rec.failed, "RequireResult(%#x, %v, %+v) failed", tt.ret, tt.err, tt.want)
		})
	}
}
