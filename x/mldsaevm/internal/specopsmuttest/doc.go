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

// Package specopsmuttest tests [specopsmut.Mutant]s of [specops.Code].
//
// [Test] runs a test against every Mutant of a Code and fails if any Mutant
// survives without being tolerated, or if any tolerance is unused.
package specopsmuttest

import (
	"github.com/arr4n/specops"

	"github.com/ava-labs/libevm/x/mldsaevm/internal/specopsmut"
)

// Protects the standard (i.e. non-dot) imports, which are required for doc
// links to resolve.
var (
	_ = specops.Code{}
	_ = specopsmut.Mutant{}
)
