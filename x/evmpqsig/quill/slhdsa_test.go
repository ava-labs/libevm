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

//go:build experimental

package quill

import (
	"testing"

	"github.com/cloudflare/circl/sign/slhdsa"

	"github.com/ava-labs/libevm/x/evmpqsig"
)

// TestSLHDSACompatibility only ensures that [evmpqsig.SLHDSA] is compatible
// with functions in this package. It is a Test* function to allow for
// inspection of verbose tests due to the required experimental tag.
func TestSLHDSACompatibility(*testing.T) {
	var _ = []any{
		InitCode[evmpqsig.SLHDSA, *slhdsa.PublicKey, []byte],
		InitCodeHash[evmpqsig.SLHDSA, *slhdsa.PublicKey, []byte],
		CodeHash[evmpqsig.SLHDSA, *slhdsa.PublicKey, []byte],
	}
}
