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
	"bytes"
	"math"
	"slices"
	"testing"

	"github.com/ethereum/go-ethereum/common"
	"github.com/holiman/uint256"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"pgregory.net/rapid"

	"github.com/ava-labs/libevm/x/evmpqsig/internal/mldsatest"
)

// An abiEncoding is the calldata of an `isValidSignature(bytes32,bytes)` call,
// split into parts that can each be changed without affecting the others.
//
// The standard encoding, as returned by [abi.Arguments.Pack] and used by all
// other tests, has an empty gap, an offset of 64, a length equal to len(sig),
// and a trailer of zeros that pads sig to a multiple of 32 bytes. The ABI
// specification also allows other encodings of the same arguments.
type abiEncoding struct {
	hash common.Hash
	// offset is the position of length, relative to the end of the selector.
	offset uint256.Int
	// gap is any bytes between the head (hash and offset) and length.
	gap     []byte
	length  uint256.Int
	sig     []byte
	trailer []byte
}

func (e *abiEncoding) calldata() []byte {
	offset, length := e.offset.Bytes32(), e.length.Bytes32()
	return slices.Concat(isValidSignatureABI.ID, e.hash[:], offset[:], e.gap, length[:], e.sig, e.trailer)
}

// sigPos returns the position of the signature in the calldata.
func (e *abiEncoding) sigPos() int {
	return len(isValidSignatureABI.ID) + 64 + len(e.gap) + 32
}

// drawEquivalentEncoding draws an encoding of hash and sig that the ABI
// specification allows but that isn't necessarily the standard one: sig MAY
// be preceded by a gap of arbitrary bytes, so its offset need not be a
// multiple of 32, and it MAY be followed by arbitrary bytes, or none, instead
// of zero padding.
func drawEquivalentEncoding(t *rapid.T, hash common.Hash, sig []byte) *abiEncoding {
	// A gap of at least 192 bytes makes the offset at least 256, so it doesn't
	// fit in a single byte. [rapid.SliceOfN] over the whole range would almost
	// never draw one because it's biased towards short slices.
	gap := rapid.OneOf(
		rapid.SliceOfN(rapid.Byte(), 0, 64),
		rapid.SliceOfN(rapid.Byte(), 192, 288),
	).Draw(t, "gap")
	return &abiEncoding{
		hash:    hash,
		offset:  *uint256.NewInt(uint64(64 + len(gap))),
		gap:     gap,
		length:  *uint256.NewInt(uint64(len(sig))),
		sig:     sig,
		trailer: rapid.SliceOfN(rapid.Byte(), 0, 64).Draw(t, "trailer"),
	}
}

// drawAtLeast2To64 draws a word that doesn't fit in 64 bits.
func drawAtLeast2To64(t *rapid.T, label string) uint256.Int {
	high := rapid.SliceOfN(rapid.Uint64(), 3, 3).Filter(func(h []uint64) bool {
		return h[0]|h[1]|h[2] != 0
	}).Draw(t, label+" bits [64,256)")
	return uint256.Int{rapid.Uint64().Draw(t, label+" bits [0,64)"), high[0], high[1], high[2]}
}

// abiDecode returns the arguments that the ABI decoder recovers from calldata,
// and whether it recovers any.
func abiDecode(calldata []byte) (hash common.Hash, sig []byte, ok bool) {
	sel := len(isValidSignatureABI.ID)
	if len(calldata) < sel {
		return hash, nil, false
	}
	args, err := isValidSignatureABI.Inputs.Unpack(calldata[sel:])
	if err != nil {
		return hash, nil, false
	}
	return args[0].([32]byte), args[1].([]byte), true
}

// TestQuillABIEncodings demonstrates that a Quill Verifier reads the signature
// from wherever its ABI encoding places it, not only from where the standard
// encoding does. It also demonstrates that a Quill Verifier rejects calldata
// from which the ABI decoder doesn't recover the signature, with one exception:
// CALLDATACOPY pads calldata with zeros, so a signature missing only trailing
// zero bytes is seen in full. Although Solidity's decoder would reject this, it
// can't be used to forge a signature, so it isn't a security risk and a
// CALLDATASIZE check would waste gas.
func TestQuillABIEncodings(t *testing.T) {
	rapid.Check(t, quillABIEncodingsProp(t, deployInitCode))
}

func FuzzQuillABIEncodings(f *testing.F) {
	f.Fuzz(rapid.MakeFuzz(quillABIEncodingsProp(f, deployInitCode)))
}

func quillABIEncodingsProp(t require.TestingT, deploy deployFunc) func(*rapid.T) {
	evm := newEVM(t)

	return func(t *rapid.T) {
		snap := evm.StateDB.Snapshot()
		defer evm.StateDB.RevertToSnapshot(snap)

		hash, s := mldsatest.DrawSignedHash(t)
		addr := deploy(t, evm, s.SK.PublicKey(), s.Context, precompileAddr)

		enc := drawEquivalentEncoding(t, hash, s.Sig)
		calldata := enc.calldata()
		gotHash, gotSig, ok := abiDecode(calldata)
		require.Truef(t, ok, "abiDecode(<equivalent encoding>) ok; calldata %#x", calldata)
		assert.Equalf(t, hash, gotHash, "abiDecode(<equivalent encoding>) hash")
		assert.Equalf(t, s.Sig, gotSig, "abiDecode(<equivalent encoding>) signature")
		if t.Failed() {
			t.FailNow()
		}

		got, _, err := evm.StaticCall(caller, addr, calldata, 30e6)
		mldsatest.RequireQuillAcceptSig(t, got, err, "isValidSignature(<equivalent encoding>)")

		argsLen := uint64(len(calldata) - len(isValidSignatureABI.ID))
		sigLen := len(s.Sig)
		var truncated []byte // nil unless set by a corruption

		corruptions := map[string]func(){
			"offset elsewhere in calldata": func() {
				o := mldsatest.NotEqual(t, rapid.Uint64Range(0, argsLen-32), enc.offset.Uint64(), "offset")
				enc.offset.SetUint64(o)
			},
			"offset beyond calldata": func() {
				enc.offset.SetUint64(rapid.Uint64Range(argsLen-31, math.MaxUint64).Draw(t, "offset"))
			},
			"offset of at least 2^64": func() {
				enc.offset = drawAtLeast2To64(t, "offset")
			},
			"offset wraps around": func() {
				// Without wrapping around, the length can't start before byte 4
				// nor the signature before byte 36. Every k puts the signature
				// somewhere from byte 0 to 35, inside the selector, the hash or
				// the offset word.
				k := rapid.Uint64Range(1, 36).Draw(t, "offset distance below 2^256")
				enc.offset.Sub(new(uint256.Int), uint256.NewInt(k))
			},
			"length off by up to 32": func() {
				d := mldsatest.NotEqual(t, rapid.IntRange(-32, 32), 0, "length delta")
				enc.length.SetUint64(uint64(sigLen + d))
			},
			"length of at least 2^64": func() {
				enc.length = drawAtLeast2To64(t, "length")
			},
			"length with non-zero most-significant byte": func() {
				// Only the most-significant byte differs from the signature's
				// length, so a Quill Verifier that overwrote it when writing
				// the precompile input would have the precompile accept.
				msb := mldsatest.NotEqual(t, rapid.Byte(), 0, "most-significant byte")
				enc.length.SetUint64(uint64(sigLen))
				enc.length[3] |= uint64(msb) << 56
			},
			"truncated before signature": func() {
				full := enc.calldata()
				truncated = full[:rapid.IntRange(len(isValidSignatureABI.ID), enc.sigPos()-1).Draw(t, "truncate")]
			},
			"truncated within signature": func() {
				full := enc.calldata()
				// CALLDATACOPY pads calldata with zeros, so removing only zero
				// bytes from the end of the signature would leave the signature
				// unchanged, as seen by the Quill Verifier. At least one
				// non-zero byte of the signature is therefore removed.
				last := enc.sigPos() + sigLen - 1
				for last >= enc.sigPos() && full[last] == 0 {
					last--
				}
				if last < enc.sigPos() {
					t.Skip("signature of only zero bytes")
				}
				truncated = full[:rapid.IntRange(enc.sigPos(), last).Draw(t, "truncate")]
			},
		}
		unhappy := mldsatest.DrawAndCall(t, corruptions, "unhappy path")

		calldata = truncated
		if calldata == nil {
			calldata = enc.calldata()
		}
		if h, sig, ok := abiDecode(calldata); ok && h == hash && bytes.Equal(sig, s.Sig) {
			t.Fatalf("ABI decoder recovers the arguments from <%s> calldata %#x so the corruption is ineffective", unhappy, calldata)
		}

		got, _, err = evm.StaticCall(caller, addr, calldata, 30e6)
		mldsatest.RequireQuillRejectSig(t, got, err, "isValidSignature(<%s>)", unhappy)
	}
}
