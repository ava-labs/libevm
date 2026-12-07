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

// Package selector maps ML-DSA parameter sets to the byte that selects them in
// precompile input.
package selector

import "crypto/mldsa"

// Of returns the byte that selects the parameter set, and whether it is
// supported.
func Of(p mldsa.Parameters) (byte, bool) {
	switch p {
	case mldsa.MLDSA44():
		return 44, true
	case mldsa.MLDSA65():
		return 65, true
	case mldsa.MLDSA87():
		return 87, true
	default:
		return 0, false
	}
}
