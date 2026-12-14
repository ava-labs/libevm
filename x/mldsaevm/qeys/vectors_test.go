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
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"slices"
	"testing"

	"github.com/c2sp/wycheproof"
	"github.com/ethereum/go-ethereum/common"
	"github.com/stretchr/testify/require"

	"github.com/ava-labs/libevm/x/mldsaevm"
	"github.com/ava-labs/libevm/x/mldsaevm/internal/mldsatest"
)

// A hexVector is an ML-DSA signature-verification test vector with
// hex-encoded fields.
type hexVector struct {
	Name      string // unique, including the source
	Algorithm string // ML-DSA-44, ML-DSA-65, or ML-DSA-87
	PublicKey string
	Ctx       string
	Msg       string
	Sig       string
	Valid     bool
	// ZeroPublicKey is whether the vector's source says that the public key's
	// t1 is zero, so the precompile deliberately rejects it.
	ZeroPublicKey bool
}

// extraVectors are tested in addition to those from Wycheproof.
var extraVectors = []hexVector{}

// wycheproofVectors returns every ML-DSA vector from Wycheproof that can be
// expressed as precompile input.
func wycheproofVectors(t *testing.T) []hexVector {
	t.Helper()

	files, err := fs.Glob(wycheproof.TestVectors, "mldsa_*_test.json")
	require.NoError(t, err, "fs.Glob(wycheproof.TestVectors, ...)")
	require.NotEmpty(t, files, "Wycheproof ML-DSA vector files")

	var vs []hexVector
	for _, file := range files {
		buf, err := fs.ReadFile(wycheproof.TestVectors, file)
		require.NoErrorf(t, err, "fs.ReadFile(wycheproof.TestVectors, %q)", file)

		var data struct {
			Algorithm  string
			Schema     string
			TestGroups []struct {
				PublicKey string
				Tests     []struct {
					TcID   int
					Ctx    string
					Msg    *string
					Sig    string
					Result string
					Flags  []string
				}
			}
		}
		require.NoErrorf(t, json.Unmarshal(buf, &data), "json.Unmarshal(<%s>, ...)", file)

		for _, g := range data.TestGroups {
			for _, tc := range g.Tests {
				if data.Schema != "mldsa_verify_schema.json" && tc.Result != "valid" {
					// A signing failure has no signature to verify.
					continue
				}
				if tc.Msg == nil {
					// Only μ is provided, which the precompile deliberately
					// doesn't accept; see the README.
					continue
				}
				if len(tc.Ctx) > 2*maxContextLength {
					// The context length is encoded as a single byte; tc.Ctx is
					// hex so has 2 characters per byte.
					continue
				}

				var valid bool
				switch tc.Result {
				case "valid":
					valid = true
				case "invalid":
				default:
					t.Fatalf("%s tcId %d: unsupported result %q", file, tc.TcID, tc.Result)
				}

				// FIPS 204 accepts these signatures but the precompile
				// deliberately doesn't; see [mldsaevm.ZeroPublicKey].
				zeroPK := slices.Contains(tc.Flags, "ZeroPublicKey")

				vs = append(vs, hexVector{
					Name:          fmt.Sprintf("wycheproof/%s/%d", file, tc.TcID),
					Algorithm:     data.Algorithm,
					PublicKey:     g.PublicKey,
					Ctx:           tc.Ctx,
					Msg:           *tc.Msg,
					Sig:           tc.Sig,
					Valid:         valid && !zeroPK,
					ZeroPublicKey: zeroPK,
				})
			}
		}
	}
	return vs
}

func TestVectors(t *testing.T) {
	evm := newEVM(t)

	for _, hv := range slices.Concat(wycheproofVectors(t), extraVectors) {
		t.Run(hv.Name, func(t *testing.T) {
			snap := evm.StateDB.Snapshot()
			defer evm.StateDB.RevertToSnapshot(snap)

			params, ok := mldsatest.ParametersByName(hv.Algorithm)
			require.Truef(t, ok, "unsupported algorithm %q", hv.Algorithm)
			sel := mldsatest.MustSelector(t, params)

			unhex := func(field, s string) []byte {
				b, err := hex.DecodeString(s)
				require.NoErrorf(t, err, "hex.DecodeString(<%s>)", field)
				return b
			}
			pub := unhex("public key", hv.PublicKey)
			ctx := unhex("context", hv.Ctx)
			msg := unhex("message", hv.Msg)
			sig := unhex("signature", hv.Sig)
			require.LessOrEqual(t, len(ctx), maxContextLength, "context length")
			if pk, err := mldsa.NewPublicKey(params, pub); err == nil { // NOTE err == nil
				require.Equalf(t, hv.ZeroPublicKey, mldsaevm.ZeroPublicKey(pk), "mldsaevm.ZeroPublicKey(<%s public key>)", params)
			}

			t.Run("precompile", func(t *testing.T) {
				// Built without [mldsaevm.Input], which rejects invalid
				// lengths that the precompile MUST also reject.
				input := slices.Concat([]byte{sel}, pub, []byte{byte(len(ctx))}, ctx, sig, msg)
				got, _, err := evm.StaticCall(caller, precompileAddr, input, 30e6)
				if hv.Valid {
					mldsatest.RequirePrecompileAcceptSig(t, got, err, "precompile verifying valid vector")
				} else {
					mldsatest.RequirePrecompileRejectSig(t, got, err, "precompile verifying invalid vector")
				}
			})

			t.Run("Qey", func(t *testing.T) {
				if len(msg) != common.HashLength {
					t.Skipf("Qeys only verify 32-byte hashes; message is %d bytes", len(msg))
				}
				pk, err := mldsa.NewPublicKey(params, pub)
				if err != nil {
					require.Falsef(t, hv.Valid, "mldsa.NewPublicKey(%s, ...) error %v for valid vector", params, err)
					t.Skipf("Invalid public key can't be used to deploy a Qey: %v", err)
				}
				if hv.ZeroPublicKey {
					_, err := InitCode(pk, string(ctx), precompileAddr)
					require.ErrorIsf(t, err, errZeroPublicKey, "InitCode(<zero %s public key>, ...)", params)
					return
				}

				addr := deployInitCode(t, evm, pk, string(ctx), precompileAddr)
				got, _, err := isValidSignature(t, evm, addr, common.Hash(msg), sig)
				if hv.Valid {
					mldsatest.RequireQeyAcceptSig(t, got, err, "Qey verifying valid vector")
				} else {
					mldsatest.RequireQeyRejectSig(t, got, err, "Qey verifying invalid vector")
				}
			})
		})
	}
}
