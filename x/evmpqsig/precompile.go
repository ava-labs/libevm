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

// Package evmpqsig provides post-quantum signature schemes for use in the EVM.
// See README.md for details.
package evmpqsig

import (
	"encoding/binary"
	"fmt"
	"slices"

	"github.com/holiman/uint256"
	"golang.org/x/crypto/cryptobyte"
)

type (
	// A Scheme is a signature scheme, such as ML-DSA (FIPS 204), that
	// [Precompile] verifies. PK is the scheme's public-key type, Msg and Ctx
	// are its representations of the message and context string, respectively,
	// and Params is its [ParamSet] type. Some of its methods are unexported so
	// only this package can implement it; see [MLDSA].
	//
	// As for [KeyScheme], the zero value MUST be ready to use and methods MUST
	// NOT rely on persisted state although they MAY cache values.
	Scheme[PK, Msg any, Ctx DomainSeparator, Params ParamSet] interface {
		KeyScheme[PK]

		params(byte) (Params, bool)
		ctx([]byte) Ctx
		msg([]byte) Msg
		pk(Params, []byte) (PK, error)
		verify(PK, Msg, []byte, Ctx) bool

		invalidInputGas() uint64
		baseGas(Params) (uint64, bool)
		gasPerMessageWord() uint64
	}

	// A KeyScheme is the part of a [Scheme] that handles public keys, which is
	// all that is required to build [Precompile] input. PK is the scheme's
	// public-key type.
	//
	// Name returns the scheme's name, e.g. "ML-DSA". ParamSetOf returns the
	// selector and parameter set of a public key, and MarshalPK returns the
	// public key's encoding, as used in [Precompile] input. MarshalPK MAY
	// return an error if it deems the key invalid, e.g. ML-DSA keys with
	// all-zero t1.
	//
	// The zero value MUST be ready to use and methods MUST NOT rely on
	// persisted state although they MAY cache values.
	KeyScheme[PK any] interface {
		Name() string
		ParamSetOf(PK) (byte, ParamSet, error)
		MarshalPK(PK) ([]byte, error)

		sealed
	}

	// sealed precludes externally defined concrete types of interfaces while
	// being embeddable in internal implementations.
	sealed interface {
		private()
	}

	// A DomainSeparator is a [Scheme]'s representation of a context string.
	DomainSeparator interface{ ~string | ~[]byte }

	// A ParamSet is a parameter set of a [Scheme], e.g. ML-DSA-65, and is
	// identified by the selector byte in [Precompile] input. PublicKeySize and
	// SignatureSize return the lengths, in bytes, of an encoded public key and
	// signature, respectively, and String returns the parameter set's name.
	ParamSet interface {
		PublicKeySize() int
		SignatureSize() int
		String() string
	}
)

// Precompile is a stateless EVM precompile that verifies signatures of the
// Scheme. It implements the libevm `vm.PrecompiledContract` interface.
//
// Input is the concatenation of:
//
//   - 1 byte: the parameter-set selector, which is specific to the Scheme;
//   - p bytes: the public key, where p is the parameter set's PublicKeySize();
//   - 32 bytes: c, the length of the context string, which MUST NOT exceed 255;
//   - c bytes: the context string;
//   - 32 bytes: s, the length of the signature, which MUST equal the parameter
//     set's SignatureSize();
//   - s bytes: the signature; and
//   - all remaining bytes: the message.
//
// Lengths are big-endian 32-byte words, as in both ABI encoding and Solidity's
// in-memory representation of `bytes`. The explicit signature length makes the
// boundary between signature and message unambiguous: input that moves bytes
// across it is rejected instead of being verified as a different split of the
// same bytes.
//
// The public key has no length as it is determined by the selector. Callers
// MUST therefore check that the public key's length is p, otherwise a missing
// or short key, e.g. from an uninitialised value, would be completed by the
// bytes that follow it, including the signature.
//
// If the signature is valid, Run returns a 32-byte word equal to 1, otherwise
// it returns empty output. Malformed input is treated as an invalid signature
// and no error is ever returned. Empty output on failure means that a call to
// an address without the precompile fails closed.
type Precompile[
	S Scheme[PK, Msg, Ctx, Params],
	PK, Msg any,
	Ctx DomainSeparator,
	Params ParamSet,
] struct{}

// parsedInput is input, as described by [Precompile], split into its
// constituent parts. It is effectively the inverse of [input].
type parsedInput[
	S Scheme[PK, Msg, Ctx, Params],
	PK, Msg any,
	Ctx DomainSeparator,
	Params ParamSet,
] struct {
	params  Params
	pk      PK
	context Ctx
	sig     []byte
	msg     Msg
	msgLen  uint64
}

// wordBytes is the length of a length word in the input to [Precompile].
const wordBytes = 32

// RequiredGas returns the gas cost of calling the precompile with the input: a
// base cost for the parameter set plus a cost per 32-byte word of the message.
// Invalid input is charged a fixed cost, which for [MLDSAPrecompile] is the lowest
// base cost.
func (p Precompile[S, PK, Msg, Ctx, Params]) RequiredGas(input []byte) uint64 {
	in, sc, ok := p.parse(input, false)
	if !ok {
		return sc.invalidInputGas()
	}
	base, ok := sc.baseGas(in.params)
	if !ok {
		return sc.invalidInputGas()
	}
	words := (in.msgLen + 31) / wordBytes
	return base + words*sc.gasPerMessageWord()
}

// Run verifies the signature encoded in the input; see [Precompile].
func (p Precompile[S, PK, Msg, Ctx, Params]) Run(input []byte) ([]byte, error) {
	if !p.verify(input) {
		return nil, nil
	}
	return []byte{31: 1}, nil
}

// verify returns whether input, as described by [Precompile], encodes a valid
// signature.
func (p Precompile[S, PK, Msg, Ctx, Params]) verify(input []byte) bool {
	in, sc, ok := p.parse(input, true)
	if !ok {
		return false
	}
	return sc.verify(in.pk, in.msg, in.sig, in.context)
}

// maxContextLength is the maximum length of a context string, as defined by
// FIPS 204 (ML-DSA) and FIPS 205 (SLH-DSA).
const maxContextLength = 255

// parse splits input, as described by [Precompile], into its parts. It returns
// false if the input is malformed, including if either length word is invalid.
// The returned `scheme` is always valid, even if the boolean is false.
func (Precompile[S, PK, Msg, Ctx, Params]) parse(in cryptobyte.String, withPubKey bool) (out parsedInput[S, PK, Msg, Ctx, Params], scheme S, retOK bool) {
	var (
		sc                     S
		sel                    byte
		pub, context, sig, msg []byte
	)

	if !in.ReadUint8(&sel) {
		return out, sc, false
	}
	params, ok := sc.params(sel)
	if !ok {
		return out, sc, false
	}
	out.params = params

	if !in.ReadBytes(&pub, params.PublicKeySize()) {
		return out, sc, false
	}
	defer func() {
		// Decoding the key with [scheme.pk] might be expensive so skip it if
		// we're just parsing for gas price or if anything else fails.
		if !withPubKey || !retOK {
			return
		}
		pk, err := sc.pk(params, pub)
		out.pk = pk
		retOK = err == nil
	}()

	c, ok := readUint256(&in)
	if !ok || !c.IsUint64() || c.Uint64() > maxContextLength {
		return out, sc, false
	}
	if !in.ReadBytes(&context, int(c.Uint64())) {
		return out, sc, false
	}
	out.context = sc.ctx(context)

	s := params.SignatureSize()
	if l, ok := readUint256(&in); !ok || !l.IsUint64() || l.Uint64() != uint64(s) || !in.ReadBytes(&sig, s) {
		return out, sc, false
	}
	out.sig = sig

	out.msgLen = uint64(len(in))
	in.ReadBytes(&msg, len(in))
	out.msg = sc.msg(msg)
	return out, sc, in.Empty()
}

func readUint256(in *cryptobyte.String) (x uint256.Int, ok bool) {
	var b []byte
	if !in.ReadBytes(&b, 32) {
		return x, false
	}
	x.SetBytes32(b)
	return x, true
}

// Input returns input for [Precompile] that verifies sig as a signature over
// msg, constrained to the given context.
func Input[
	S KeyScheme[PK],
	PK any,
	Ctx DomainSeparator,
](pk PK, sig []byte, context Ctx, msg []byte) ([]byte, error) {
	var sc S
	sel, params, err := sc.ParamSetOf(pk)
	if err != nil {
		return nil, err
	}
	if n := params.SignatureSize(); len(sig) != n {
		return nil, fmt.Errorf("%s signature of length %d; MUST be %d", params.String(), len(sig), n)
	}
	if n := len(context); n > maxContextLength {
		return nil, fmt.Errorf("context of length %d exceeds maximum of %d", n, maxContextLength)
	}
	pub, err := sc.MarshalPK(pk)
	if err != nil {
		return nil, err
	}

	word := func(n int) []byte {
		return binary.BigEndian.AppendUint64(make([]byte, wordBytes-8, wordBytes), uint64(n))
	}
	return slices.Concat(
		[]byte{sel}, pub,
		word(len(context)), []byte(context),
		word(params.SignatureSize()), sig,
		msg,
	), nil
}
