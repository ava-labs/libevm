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

package qeys

import (
	"crypto/mldsa"
	"fmt"
	"slices"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"
)

// maxContextLength is the maximum length of an ML-DSA context string, as
// defined by FIPS 204.
const maxContextLength = 255

// InitCode returns the init code of a Qey that verifies ML-DSA signatures by
// pk, with the context string, by calling the
// [github.com/ava-labs/libevm/x/mldsaevm.Precompile] at the specified address.
// The public key and context are stored in the Qey's own code, coupling the
// Qey's address to both.
//
// `isValidSignature(bytes32 hash, bytes signature)` returns the ERC-1271
// magic value if `signature`, as returned by [Signature], is valid over
// `hash` with the context, otherwise it returns zero. All other calls revert,
// as do any call or deployment with non-zero value.
//
// The context MUST NOT be longer than 255 bytes. Any shorter context,
// including an empty one, is accepted, but a non-empty context unique to Qeys
// is RECOMMENDED so that signatures over 32-byte messages for other purposes
// can't be used with a Qey.
func InitCode(pk *mldsa.PublicKey, context string, precompile common.Address) ([]byte, error) {
	rt, err := runtimeCode(pk, context, precompile)
	if err != nil {
		return nil, err
	}
	runtime, err := rt.Compile()
	if err != nil {
		return nil, fmt.Errorf("compiling runtime code: %v", err)
	}
	return initCode(runtime).Compile()
}

// CodeHash returns the hash of the code deployed by [InitCode] with the same
// arguments.
func CodeHash(pk *mldsa.PublicKey, context string, precompile common.Address) (common.Hash, error) {
	rt, err := runtimeCode(pk, context, precompile)
	if err != nil {
		return common.Hash{}, err
	}
	runtime, err := rt.Compile()
	if err != nil {
		return common.Hash{}, err
	}
	return crypto.Keccak256Hash(runtime), nil
}

// Signature returns the `signature` argument for `isValidSignature()`, which is
// the signature itself, of length [mldsa.Parameters.SignatureSize]. The context
// is fixed by the Qey so is not included.
//
// The message signed MUST be the `bytes32` hash argument, and the context MUST
// be the one passed to [InitCode].
func Signature(p mldsa.Parameters, sig []byte) ([]byte, error) {
	if n := p.SignatureSize(); len(sig) != n {
		return nil, fmt.Errorf("%s signature of length %d; MUST be %d", p, len(sig), n)
	}
	return slices.Clone(sig), nil
}
