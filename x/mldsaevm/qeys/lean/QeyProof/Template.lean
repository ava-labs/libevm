import EvmYul.EVM.Semantics

/-!
# Qey runtime code

The runtime code of a Qey is `template sigLen prefixLen ++ inputPrefix`, where
`inputPrefix = v ‖ pk ‖ c ‖ context` and `prefixLen = inputPrefix.size`.
-/

namespace QeyProof

open EvmYul

/-- Big-endian 2-byte immediate of a `PUSH2`. -/
def imm2 (n : ℕ) : List UInt8 := [UInt8.ofNat (n / 256), UInt8.ofNat (n % 256)]

/-- The ERC-1271 `isValidSignature(bytes32,bytes)` selector. -/
def selectorBytes : List UInt8 := [0x16, 0x26, 0xba, 0x7e]

/-- Address of the ML-DSA precompile, as used by the Go tests (placeholder). -/
def precompileAddrBytes : List UInt8 :=
  [0x4d, 0x4c, 0x2d, 0x44, 0x53, 0x41, 0x20, 0x70, 0x72, 0x65, 0x63, 0x6f, 0x6d, 0x70, 0x69, 0x6c, 0x65]

/-- Length of the template, which is also the offset of the input prefix. -/
def templateLen : ℕ := 120

def templateList (sigLen prefixLen : ℕ) : List UInt8 :=
  [0x63] ++ selectorBytes ++                          -- 0  PUSH4 selector
  [0x5f, 0x35, 0x60, 0xe0, 0x1c, 0x14, 0x34, 0x15,    -- 5  PUSH0 CALLDATALOAD PUSH1 224 SHR EQ CALLVALUE ISZERO
   0x16, 0x60, 0x14, 0x57, 0x5f, 0x5f, 0xfd,          -- 13 AND PUSH1 20 JUMPI PUSH0 PUSH0 REVERT
   0x5b, 0x60, 0x24, 0x35, 0x60, 0x24, 0x01, 0x61] ++ -- 20 JUMPDEST PUSH1 36 CALLDATALOAD PUSH1 36 ADD PUSH2
  imm2 sigLen ++                                      -- 28 sigLen
  [0x60, 0x20, 0x82, 0x03, 0x35, 0x14, 0x60, 0x2b,    -- 30 PUSH1 32 DUP3 SUB CALLDATALOAD EQ PUSH1 43
   0x57, 0x60, 0x20, 0x5f, 0xf3,                      -- 38 JUMPI PUSH1 32 PUSH0 RETURN
   0x5b, 0x60, 0x04, 0x35, 0x61] ++                   -- 43 JUMPDEST PUSH1 4 CALLDATALOAD PUSH2
  imm2 (prefixLen + sigLen) ++                        -- 48
  [0x52, 0x61] ++ imm2 sigLen ++                      -- 50 MSTORE PUSH2 sigLen
  [0x81, 0x61] ++ imm2 prefixLen ++                   -- 54 DUP2 PUSH2 prefixLen
  [0x37, 0x61] ++ imm2 prefixLen ++                   -- 58 CALLDATACOPY PUSH2 prefixLen
  [0x60, 0x78, 0x5f, 0x39, 0x60, 0x20, 0x5f, 0x61] ++ -- 62 PUSH1 120 PUSH0 CODECOPY PUSH1 32 PUSH0 PUSH2
  imm2 (prefixLen + sigLen + 32) ++                   -- 70
  [0x5f, 0x70] ++ precompileAddrBytes ++              -- 72 PUSH0 PUSH17 precompile
  [0x5a, 0xfa, 0x60, 0x01, 0x5f, 0x51, 0x14, 0x60,    -- 91 GAS STATICCALL PUSH1 1 PUSH0 MLOAD EQ PUSH1 32
   0x20, 0x3d, 0x14, 0x16, 0x81, 0x16, 0x63] ++       -- 99 RETURNDATASIZE EQ AND DUP2 AND PUSH4 selector
  selectorBytes ++
  [0x60, 0xe0, 0x1b, 0x02, 0x5f, 0x52, 0x60, 0x20,    -- 110 PUSH1 224 SHL MUL PUSH0 MSTORE PUSH1 32
   0x5f, 0xf3]                                        -- 118 PUSH0 RETURN

example : (templateList 2420 1314).length = templateLen := rfl

end QeyProof
