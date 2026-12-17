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

// Package paramset enumerates the supported ML-DSA parameter sets and maps them
// to the byte that selects them in precompile input.
package paramset

import "crypto/mldsa"

// All returns all supported parameter sets.
func All() []mldsa.Parameters {
	return []mldsa.Parameters{mldsa.MLDSA44(), mldsa.MLDSA65(), mldsa.MLDSA87()}
}

// Selector returns the byte that selects the parameter set, and whether it is
// supported.
func Selector(p mldsa.Parameters) (byte, bool) {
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

// FromSelector is the inverse of [Selector].
func FromSelector(s byte) (mldsa.Parameters, bool) {
	for _, p := range All() {
		if t, _ := Selector(p); t == s {
			return p, true
		}
	}
	return mldsa.Parameters{}, false
}
