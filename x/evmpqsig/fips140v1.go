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


//go:build fips140v1.0

package evmpqsig

// The go command sets the fips140v1.0 build tag when building against v1.0.0
// of the FIPS 140-3 Go Cryptographic Module (GOFIPS140=v1.0.0), which doesn't
// include ML-DSA. [crypto/mldsa] then rejects every public key so
// [MLDSAPrecompile] would reject every signature, causing disagreement between
// validators. The undefined identifier deliberately prevents such builds.
var _ = mldsaUnavailableInFIPS140GoCryptographicModuleV1_0_0
