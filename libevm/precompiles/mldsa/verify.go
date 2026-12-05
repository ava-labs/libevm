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

package mldsa

import (
	"fmt"

	// TODO(arr4n) filippo.io/mldsa is a drop-in replacement for crypto/mldsa
	// and from Go 1.27 onwards is merely a wrapper. Switch to the stdlib
	// version when possible.
	"filippo.io/mldsa"

	"github.com/ava-labs/libevm/common"
	"github.com/ava-labs/libevm/core/vm"
)

func verifyWithPubkeyFromAddress(env vm.PrecompileEnvironment, params mldsa.Parameters, pub common.Address, sig, msg []byte, context string) (result, error) {
	sdb, ok := env.ReadOnlyState()
	if !ok {
		// This implies a bug in the implementation as read-only state is only
		// blocked in pure functions.
		return result{}, vm.RevertError{'T', 'O', 'D', 'O'}
	}
	return verify(env, params, sdb.GetCode(pub), sig, msg, context)
}

func verify(env vm.PrecompileEnvironment, params mldsa.Parameters, pub, sig, msg []byte, context string) (result, error) {
	if len(sig) != params.SignatureSize() {
		return result{}, WrongSignatureLen{params, sig}
	}
	pk, err := mldsa.NewPublicKey(params, pub)
	if err != nil {
		return result{}, InvalidPubKey{params, err}
	}
	if err := mldsa.Verify(pk, msg, sig, &mldsa.Options{Context: context}); err != nil {
		return result{}, VerificationFailed{params, err}
	}
	return result{31: 1}, nil
}

type WrongSignatureLen struct {
	params mldsa.Parameters
	sig    []byte
}

func (e WrongSignatureLen) Error() string {
	return fmt.Sprintf("signature of length %d not valid for %s; MUST be %d", len(e.sig), e.params.String(), e.params.SignatureSize())
}

type InvalidPubKey struct {
	params mldsa.Parameters
	err    error
}

func (e InvalidPubKey) Error() string {
	return fmt.Sprintf("invalid public key for %s: %v", e.params.String(), e.err)
}

type VerificationFailed struct {
	params mldsa.Parameters
	err    error
}

func (e VerificationFailed) Error() string {
	return fmt.Sprintf("%s verfication failed: %v", e.params.String(), e.err)
}
