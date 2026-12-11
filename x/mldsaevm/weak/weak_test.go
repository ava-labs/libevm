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

package weak

import (
	"crypto/mldsa"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/ava-labs/libevm/x/mldsaevm/internal/paramset"
)

func TestGeneratedKeysNotWeak(t *testing.T) {
	for _, params := range paramset.All() {
		t.Run(params.String(), func(t *testing.T) {
			for range 32 {
				sk, err := mldsa.GenerateKey(params)
				require.NoErrorf(t, err, "mldsa.GenerateKey(%s)", params)
				require.Falsef(t, PublicKey(sk.PublicKey()), "PublicKey(mldsa.GenerateKey(%s))", params)
			}
		})
	}
}
