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
	"errors"

	"filippo.io/mldsa"

	"github.com/ava-labs/libevm/accounts/abi"
	"github.com/ava-labs/libevm/common"
	"github.com/ava-labs/libevm/core/vm"
	"github.com/ava-labs/libevm/crypto"
	"github.com/ava-labs/libevm/libevm/precompiles/mldsa/mldsasol"
)

var erc1271MagicBytes [4]uint8

func init() {
	copy(
		erc1271MagicBytes[:],
		crypto.Keccak256([]byte("isValidSignature(bytes32,bytes)")),
	)
}

func BuildERC1271(pk *mldsa.PublicKey, sig []byte, context string, pubKeyInAddress bool) ([]byte, error) {
	params := pk.Parameters()
	if len(sig) != params.SignatureSize() {
		return nil, WrongSignatureLen{params, sig}
	}

	pub := pk.Bytes()
	if pubKeyInAddress {
		pub = PublicKeyAddress(pub).Bytes()
	}

	const nSel = abi.SelectorByteLen
	nPub := len(pub)
	out := make([]byte, nSel+nPub+len(sig)+len(context))

	sel := selectors[params][pubKeyInAddress]
	copy(out, sel.Bytes())

	copy(out[nSel:], pub)
	copy(out[nSel+nPub:], sig)
	copy(out[nSel+nPub+len(sig):], context)

	return out, nil
}

func verifyERC1271(env vm.PrecompileEnvironment, hash [32]uint8, data []byte) error {
	if len(data) < abi.SelectorByteLen {
		return errors.New("")
	}

	conf, ok := bySelector[abi.ExtractSelector(data)]
	if !ok {
		return errors.New("")
	}
	params, stored := conf.params, conf.stored
	data = data[abi.SelectorByteLen:]

	pubSize := params.PublicKeySize()
	if stored {
		pubSize = common.AddressLength
	}
	sigSize := params.SignatureSize()
	minSize := pubSize + sigSize
	if len(data) < minSize {
		return errors.New("")
	}

	pub := data[:pubSize]
	sig := data[pubSize:minSize]
	context := string(data[minSize:])

	var err error
	if stored {
		_, err = verifyWithPubkeyFromAddress(env, params, common.BytesToAddress(pub), sig, hash[:], context)
	} else {
		_, err = verify(env, params, pub, sig, hash[:], context)
	}
	return err
}

var (
	bySelector = map[abi.Selector]struct {
		params mldsa.Parameters
		stored bool
	}{
		mldsasol.MLDSA440Selector: {mldsa.MLDSA44(), false},
		mldsasol.MLDSA44Selector:  {mldsa.MLDSA44(), true},
		mldsasol.MLDSA650Selector: {mldsa.MLDSA65(), false},
		mldsasol.MLDSA65Selector:  {mldsa.MLDSA65(), true},
		mldsasol.MLDSA870Selector: {mldsa.MLDSA87(), false},
		mldsasol.MLDSA87Selector:  {mldsa.MLDSA87(), true},
	}

	selectors = make(map[mldsa.Parameters]map[bool]abi.Selector)
)

func init() {
	for sel, config := range bySelector {
		p, ok := selectors[config.params]
		if !ok {
			p = make(map[bool]abi.Selector)
			selectors[config.params] = p
		}
		p[config.stored] = sel
	}
}
