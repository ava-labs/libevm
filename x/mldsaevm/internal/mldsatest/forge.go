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

package mldsatest

import (
	"crypto/mldsa"
	"crypto/sha3"
	"errors"
	"fmt"

	"github.com/ava-labs/libevm/x/mldsaevm/weak"
)

// forgeParams holds the FIPS 204 parameters needed to forge a signature for a
// public key whose t1 component is zero.
type forgeParams struct {
	k, l        int // matrix dimensions
	gamma1Bits  int // bitlen of 2*gamma1 - 1, i.e. log2(gamma1)+1
	omega       int // max hints
	lambdaBytes int // len(c~) = lambda/4
	w1Bits      int // bitlen((q-1)/(2*gamma2) - 1)
}

var forgeTable = map[mldsa.Parameters]forgeParams{
	mldsa.MLDSA44(): {k: 4, l: 4, gamma1Bits: 18, omega: 80, lambdaBytes: 32, w1Bits: 6},
	mldsa.MLDSA65(): {k: 6, l: 5, gamma1Bits: 20, omega: 55, lambdaBytes: 48, w1Bits: 4},
	mldsa.MLDSA87(): {k: 8, l: 7, gamma1Bits: 20, omega: 75, lambdaBytes: 64, w1Bits: 4},
}

// ZeroT1PublicKey returns rho || 0...0, a well-formed encoding of a public key
// whose t1 vector is zero. rho is arbitrary; the all-zero key is rho = 0.
func ZeroT1PublicKey(params mldsa.Parameters, rho [32]byte) (*mldsa.PublicKey, error) {
	return mldsa.NewPublicKey(
		params,
		append(rho[:], make([]byte, params.PublicKeySize()-32)...),
	)
}

// ForgeZeroT1Sig returns a signature over msg, with context ctx, that a FIPS 204
// verifier accepts for ANY public key with t1 = 0, without a private key. Such
// keys can be constructed with [ZeroT1PublicKey].
//
// With t1 = 0, w' = A*z - c*t1*2^d = A*z. Choosing z = 0 and no hints gives
// w1' = 0 regardless of rho or c, so the only check left is
// c~ == H(mu || w1Encode(0)), which anyone can compute.
func ForgeZeroT1Sig(pk *mldsa.PublicKey, context string, msg []byte) ([]byte, error) {
	p, ok := forgeTable[pk.Parameters()]
	if !ok {
		return nil, errors.New("invalid parameter set")
	}
	if len(context) > maxContextLength {
		return nil, fmt.Errorf("context too long")
	}

	tr := shake(64, pk.Bytes())
	mPrime := append([]byte{0, byte(len(context))}, context...) // pure ML-DSA domain separator
	mu := shake(64, tr, mPrime, msg)
	w1 := make([]byte, p.k*256*p.w1Bits/8) // w1Encode(0)
	cTilde := shake(p.lambdaBytes, mu, w1)

	// z = 0 is encoded coefficient-wise as gamma1 - 0 = gamma1.
	zBytes := p.l * 256 * p.gamma1Bits / 8
	z := make([]byte, zBytes)
	for i := 0; i < p.l*256; i++ {
		bit := i*p.gamma1Bits + (p.gamma1Bits - 1) // gamma1 is the top bit of the field
		z[bit/8] |= 1 << (bit % 8)
	}
	hints := make([]byte, p.omega+p.k) // no hints

	sig := append(cTilde, z...)
	return append(sig, hints...), nil
}

// WeakT1PublicKey returns rho || pack(t1) where every t1 coefficient is 0 or
// [weak.CoeffMax], chosen by mask (bit i of the flattened k*256 coefficients; a mask
// shorter than needed is treated as zero-extended). Every such key admits
// [ForgeWeakT1Sig]. All-zero mask is the zero-t1 key; all-ones is rho || 0xFF...FF.
func WeakT1PublicKey(params mldsa.Parameters, rho [32]byte, mask []byte) (*mldsa.PublicKey, error) {
	p, ok := forgeTable[params]
	if !ok {
		return nil, errors.New("invalid parameter set")
	}
	n := p.k * 256
	t1 := make([]byte, n*10/8)
	for i := 0; i < n; i++ {
		if i/8 >= len(mask) || mask[i/8]>>(i%8)&1 == 0 {
			continue
		}
		for b := 0; b < 10; b++ { // SimpleBitPack, little-endian bit order
			if weak.CoeffMax>>b&1 == 0 {
				continue
			}
			bit := i*10 + b
			t1[bit/8] |= 1 << (bit % 8)
		}
	}
	return mldsa.NewPublicKey(params, append(rho[:], t1...))
}

// ForgeWeakT1Sig returns a signature over msg with context ctx that a FIPS 204
// verifier accepts, without a private key, for any pk from [WeakT1PublicKey].
//
// With z = 0: w' = -c*t1*2^d. Each t1*2^d coefficient is 0 or -1 mod q, so
// w' has coefficients bounded by tau (<= 60) < gamma2, HighBits(w') = 0, and
// with no hints w1' = 0. The only remaining check is c~ == H(mu || w1Encode(0)),
// which uses public data only. Not valid for other t1 values in general.
func ForgeWeakT1Sig(pk *mldsa.PublicKey, context string, msg []byte) ([]byte, error) {
	p, ok := forgeTable[pk.Parameters()]
	if !ok {
		return nil, errors.New("invalid parameter set")
	}
	if len(context) > maxContextLength {
		return nil, fmt.Errorf("context too long")
	}

	tr := shake(64, pk.Bytes())
	mu := shake(64, tr, []byte{0, byte(len(context))}, []byte(context), msg)
	cTilde := shake(p.lambdaBytes, mu, make([]byte, p.k*256*p.w1Bits/8))

	// z = 0 is packed as gamma1 - 0 = gamma1: the top bit of each field.
	z := make([]byte, p.l*256*p.gamma1Bits/8)
	for i := 0; i < p.l*256; i++ {
		bit := i*p.gamma1Bits + p.gamma1Bits - 1
		z[bit/8] |= 1 << (bit % 8)
	}
	sig := append(cTilde, z...)
	return append(sig, make([]byte, p.omega+p.k)...), nil // no hints
}

func shake(n int, parts ...[]byte) []byte {
	h := sha3.NewSHAKE256()
	for _, b := range parts {
		h.Write(b)
	}
	out := make([]byte, n)
	h.Read(out)
	return out
}
