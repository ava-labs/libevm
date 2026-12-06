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

// Package mldsa provides an EVM precompile for verifying ML-DSA signatures.
package mldsa

import (
	"filippo.io/mldsa"

	"github.com/ava-labs/libevm/common"
	"github.com/ava-labs/libevm/core/vm"
	"github.com/ava-labs/libevm/crypto"
	"github.com/ava-labs/libevm/libevm/precompiles/mldsa/mldsasol"
)

func NewPrecompile() vm.PrecompiledContract {
	return mldsasol.New(precompile{})
}

type precompile struct{}

func (precompile) Fallback(vm.PrecompileEnvironment, []byte) ([]byte, error) {
	return nil, vm.ErrExecutionReverted
}

var salt = crypto.Keccak256Hash([]byte("ML-DSA_PublicKey"))

func PublicKeyAddress(pub []byte) common.Address {
	// TODO(arr4n): merge the PR that includes env.Create2() and append a prefix
	// to init-code such that it returns the pubkey. This will result in a different
	// address but have the same effect while using the correct pathway.
	return crypto.CreateAddress2(common.Address{}, salt, crypto.Keccak256(pub))
}

func (precompile) StorePublicKey(env vm.PrecompileEnvironment, pub []byte) (common.Address, error) {
	sdb, err := env.StateDB()
	if err != nil {
		return common.Address{}, err
	}

	addr := PublicKeyAddress(pub)
	if sdb.GetNonce(addr) != 0 || sdb.GetCodeHash(addr) != (common.Hash{}) {
		return addr, vm.ErrContractAddressCollision
	}
	sdb.SetCode(addr, pub)
	return addr, nil
}

type result = [32]uint8

func (precompile) MLDSA44(env vm.PrecompileEnvironment, pub common.Address, sig, msg []byte, context string) (result, error) {
	return verifyWithPubkeyFromAddress(env, mldsa.MLDSA44(), pub, sig, msg, context)
}

func (precompile) MLDSA440(env vm.PrecompileEnvironment, pub, sig, msg []byte, context string) (result, error) {
	return verify(env, mldsa.MLDSA44(), pub, sig, msg, context)
}

func (precompile) MLDSA65(env vm.PrecompileEnvironment, pub common.Address, sig, msg []byte, context string) (result, error) {
	return verifyWithPubkeyFromAddress(env, mldsa.MLDSA65(), pub, sig, msg, context)
}

func (precompile) MLDSA650(env vm.PrecompileEnvironment, pub, sig, msg []byte, context string) (result, error) {
	return verify(env, mldsa.MLDSA65(), pub, sig, msg, context)
}

func (precompile) MLDSA87(env vm.PrecompileEnvironment, pub common.Address, sig, msg []byte, context string) (result, error) {
	return verifyWithPubkeyFromAddress(env, mldsa.MLDSA87(), pub, sig, msg, context)
}

func (precompile) MLDSA870(env vm.PrecompileEnvironment, pub, sig, msg []byte, context string) (result, error) {
	return verify(env, mldsa.MLDSA87(), pub, sig, msg, context)
}

func (precompile) IsValidSignature(env vm.PrecompileEnvironment, hash [32]uint8, data []byte) ([4]uint8, error) {
	if err := verifyERC1271(env, hash, data); err != nil {
		return [4]uint8{}, err
	}
	return erc1271MagicBytes, nil
}
