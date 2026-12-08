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

// InitCode returns the init code of a Qey that verifies ML-DSA signatures by
// pk, by calling the [github.com/ava-labs/libevm/x/mldsaevm.Precompile] at the
// specified address. The public key is stored in the Qey's own code, coupling
// the Qey's address to a single public key.
//
// `isValidSignature(bytes32 hash, bytes signature)` returns the ERC-1271
// magic value if `signature`, as returned by [Signature], is valid over
// `hash`, otherwise it returns zero. All other calls revert, as do any call or
// deployment with non-zero value.
func InitCode(pk *mldsa.PublicKey, precompile common.Address) ([]byte, error) {
	rt, err := runtimeCode(pk, precompile)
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
func CodeHash(pk *mldsa.PublicKey, precompile common.Address) (common.Hash, error) {
	rt, err := runtimeCode(pk, precompile)
	if err != nil {
		return common.Hash{}, err
	}
	runtime, err := rt.Compile()
	if err != nil {
		return common.Hash{}, err
	}
	return crypto.Keccak256Hash(runtime), nil
}

// Signature returns the `signature` argument for `isValidSignature()`,
// which is the concatenation of:
//
//   - s bytes: the signature, where s is [mldsa.Parameters.SignatureSize];
//   - 1 byte: c, the length of the context string; and
//   - c bytes: the context string.
//
// The message signed MUST be the `bytes32` hash argument.
func Signature(p mldsa.Parameters, sig []byte, context string) ([]byte, error) {
	if n := p.SignatureSize(); len(sig) != n {
		return nil, fmt.Errorf("%s signature of length %d; MUST be %d", p, len(sig), n)
	}
	if n := len(context); n > 255 {
		return nil, fmt.Errorf("context of length %d exceeds FIPS 204 maximum of 255", n)
	}
	return slices.Concat(sig, []byte{byte(len(context))}, []byte(context)), nil
}
