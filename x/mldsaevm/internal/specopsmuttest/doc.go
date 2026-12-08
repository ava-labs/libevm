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

// Package specopsmuttest provides mutation testing of [specops.Code].
//
// A [Mutant] is a copy of a Code with a single, small change, such as a
// replaced opcode, an off-by-one pushed value, or a pair of swapped arguments.
// [Test] runs a test against every Mutant of a Code; a test that fails is said
// to have killed the Mutant, while a Mutant that passes the test has survived
// and therefore indicates either a gap in the test or a change that doesn't
// affect behaviour.
package specopsmuttest

import "github.com/arr4n/specops"

// Protects the standard (i.e. non-dot) import of specops, which is required
// for doc links to resolve.
var _ = specops.Code{}
