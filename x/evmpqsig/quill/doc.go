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

// Package quill provides the Quill Verifier: an ERC-1271 contract, written in
// [specops], that verifies ML-DSA signatures with the
// [github.com/ava-labs/libevm/x/evmpqsig.MLDSAPrecompile] and couples a single
// public key to an address by storing the public key in the Quill Verifier's
// own code.
package quill

import "github.com/arr4n/specops"

// Protects the standard (i.e. non-dot) import of specops, which is required
// for doc links to resolve.
var _ = specops.Code{}
