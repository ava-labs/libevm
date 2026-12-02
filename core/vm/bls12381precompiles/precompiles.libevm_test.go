package bls12381precompiles

import (
	"embed"
	"encoding/hex"
	"encoding/json"
	"io/fs"
	"strings"
	"testing"

	"github.com/arr4n/shed/testerr"
	"github.com/ava-labs/libevm/core/vm"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

//go:embed testdata/*.json
var testdata embed.FS

type testCase struct {
	Name            string
	Input, Expected hexString
	Gas             uint64
	ExpectedError   string
}

type hexString []byte

var _ json.Unmarshaler = (*hexString)(nil)

func (h *hexString) UnmarshalJSON(b []byte) error {
	var s string
	if err := json.Unmarshal(b, &s); err != nil {
		return err
	}
	hs, err := hex.DecodeString(s)
	if err != nil {
		return err
	}
	*h = hs
	return nil
}

func TestPrecompiles(t *testing.T) {
	precompiles := map[string]vm.PrecompiledContract{
		"blsG1Add":      &bls12381G1Add{},
		"blsG2Add":      &bls12381G2Add{},
		"blsG1MultiExp": &bls12381G1MultiExp{},
		"blsG2MultiExp": &bls12381G2MultiExp{},
		"blsG1Mul":      nil,
		"blsG2Mul":      nil,
		"blsMapG1":      &bls12381MapG1{},
		"blsMapG2":      &bls12381MapG2{},
		"blsPairing":    &bls12381Pairing{},
	}

	fs.WalkDir(testdata, ".", func(path string, d fs.DirEntry, err error) error {
		require.NoError(t, err)
		if d.IsDir() {
			return nil
		}

		name := strings.TrimSuffix(d.Name(), ".json")
		const failPrefix = "fail-"
		passes := !strings.HasPrefix(name, failPrefix)
		name = strings.TrimPrefix(name, failPrefix)

		sut, ok := precompiles[name]
		assert.True(t, ok, name)
		if sut == nil { // DO NOT MERGE
			return nil
		}

		buf, err := testdata.ReadFile(path)
		require.NoError(t, err)

		var cs []testCase
		require.NoError(t, json.Unmarshal(buf, &cs))
		for _, c := range cs {
			got, err := sut.Run(c.Input)
			assert.Equal(t, []byte(c.Expected), got)

			var wantErr testerr.Want
			if passes {
				assert.Equal(t, c.Gas, sut.RequiredGas(c.Input))
			} else {
				wantErr = testerr.Contains(c.ExpectedError)
			}
			assert.Empty(t, testerr.Diff(err, wantErr))
		}

		return nil
	})
}
