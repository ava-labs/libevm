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

package quill

import (
	"fmt"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"

	"github.com/ava-labs/libevm/x/evmpqsig"
)

// maxContextLength is the maximum length of a context string, as defined by
// FIPS 204 (ML-DSA) and FIPS 205 (SLH-DSA).
const maxContextLength = 255

// InitCode returns the init code of a Quill Verifier that verifies signatures,
// of the Scheme S, by pk, with the context string, by calling the
// [github.com/ava-labs/libevm/x/evmpqsig.Precompile] for S at the specified
// address. The public key and context are stored in the Quill Verifier's own
// code, coupling the Quill Verifier's address to both.
//
// `isValidSignature(bytes32 hash, bytes signature)` returns the ERC-1271
// magic value if `signature` is valid over `hash` with the context, otherwise
// it returns zero. All other calls revert, as do any call or deployment with
// non-zero value.
//
// InitCode returns an error if S's MarshalPK method does, e.g. if
// [github.com/ava-labs/libevm/x/evmpqsig.ZeroMLDSAPublicKey] returns true for
// an ML-DSA public key, as the precompile rejects every signature for such
// keys.
//
// The context MUST NOT be longer than 255 bytes. Any shorter context, including
// an empty one, is accepted, but a non-empty context unique to Quill Verifiers
// is RECOMMENDED so that signatures over 32-byte messages for other purposes
// can't be used with a Quill Verifier.
func InitCode[
	S evmpqsig.Scheme[PK, Msg, Ctx, Params],
	PK, Msg any,
	Ctx evmpqsig.DomainSeparator,
	Params evmpqsig.ParamSet,
](pk PK, context Ctx, precompile common.Address) ([]byte, error) {
	rt, err := runtimeCode[S](pk, context, precompile)
	if err != nil {
		return nil, err
	}
	runtime, err := rt.Compile()
	if err != nil {
		return nil, fmt.Errorf("compiling runtime code: %v", err)
	}
	return initCode(runtime).Compile()
}

// InitCodeHash returns the hash of [InitCode] with the same arguments, which is
// the hash required by [crypto.CreateAddress2] to compute the address of a
// Quill Verifier deployed with CREATE2.
func InitCodeHash[
	S evmpqsig.Scheme[PK, Msg, Ctx, Params],
	PK, Msg any,
	Ctx evmpqsig.DomainSeparator,
	Params evmpqsig.ParamSet,
](pk PK, context Ctx, precompile common.Address) (common.Hash, error) {
	init, err := InitCode[S](pk, context, precompile)
	if err != nil {
		return common.Hash{}, err
	}
	return crypto.Keccak256Hash(init), nil
}

// CodeHash returns the hash of the code deployed by [InitCode] with the same
// arguments. It is NOT the hash used to compute a CREATE2 address; see
// [InitCodeHash].
func CodeHash[
	S evmpqsig.Scheme[PK, Msg, Ctx, Params],
	PK, Msg any,
	Ctx evmpqsig.DomainSeparator,
	Params evmpqsig.ParamSet,
](pk PK, context Ctx, precompile common.Address) (common.Hash, error) {
	rt, err := runtimeCode[S](pk, context, precompile)
	if err != nil {
		return common.Hash{}, err
	}
	runtime, err := rt.Compile()
	if err != nil {
		return common.Hash{}, err
	}
	return crypto.Keccak256Hash(runtime), nil
}
