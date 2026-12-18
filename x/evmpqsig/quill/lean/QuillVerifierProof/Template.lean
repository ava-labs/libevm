import EvmYul.EVM.Semantics

/-!
# Quill Verifier runtime code

The runtime code of a Quill Verifier is `template sigLen prefixLen ++ inputPrefix`, where
`inputPrefix = v ‖ pk ‖ c ‖ context`, with `c` a 32-byte word, and
`prefixLen = inputPrefix.size`.
-/

namespace QuillVerifierProof

open EvmYul

/-- Big-endian 2-byte immediate of a `PUSH2`. -/
def imm2 (n : ℕ) : List UInt8 := [UInt8.ofNat (n / 256), UInt8.ofNat (n % 256)]

/-- The ERC-1271 `isValidSignature(bytes32,bytes)` selector. -/
def selectorBytes : List UInt8 := [0x16, 0x26, 0xba, 0x7e]

/-- Address of the ML-DSA precompile (placeholder): 20 bytes of `0x11`. -/
def precompileAddrBytes : List UInt8 := List.replicate 20 0x11

/-- Length of the template, which is also the offset of the input prefix. -/
def templateLen : ℕ := 105

def templateList (sigLen prefixLen : ℕ) : List UInt8 :=
  [0x63] ++ selectorBytes ++                          -- 0  PUSH4 selector
  [0x5f, 0x35, 0x60, 0xe0, 0x1c, 0x14, 0x34, 0x15,    -- 5  PUSH0 CALLDATALOAD PUSH1 224 SHR EQ CALLVALUE ISZERO
   0x16, 0x60, 0x14, 0x57, 0x5f, 0x5f, 0xfd,          -- 13 AND PUSH1 20 JUMPI PUSH0 PUSH0 REVERT
   0x5b, 0x60, 0x04, 0x35, 0x61] ++                   -- 20 JUMPDEST PUSH1 4 CALLDATALOAD PUSH2
  imm2 (prefixLen + (32 + sigLen)) ++                 -- 25
  [0x52, 0x61] ++ imm2 (32 + sigLen) ++               -- 27 MSTORE PUSH2 32+sigLen
  [0x60, 0x24, 0x35, 0x60, 0x04, 0x01, 0x61] ++       -- 31 PUSH1 36 CALLDATALOAD PUSH1 4 ADD PUSH2
  imm2 prefixLen ++                                   -- 38
  [0x37, 0x61] ++ imm2 prefixLen ++                   -- 40 CALLDATACOPY PUSH2 prefixLen
  [0x60, 0x69, 0x5f, 0x39, 0x60, 0x20, 0x5f, 0x61] ++ -- 44 PUSH1 105 PUSH0 CODECOPY PUSH1 32 PUSH0 PUSH2
  imm2 (prefixLen + (32 + sigLen) + 32) ++            -- 52
  [0x5f, 0x73] ++ precompileAddrBytes ++              -- 54 PUSH0 PUSH20 precompile
  [0x5a, 0xfa, 0x60, 0x01, 0x5f, 0x51, 0x14, 0x60,    -- 76 GAS STATICCALL PUSH1 1 PUSH0 MLOAD EQ PUSH1 32
   0x20, 0x3d, 0x14, 0x16, 0x81, 0x16, 0x63] ++       -- 84 RETURNDATASIZE EQ AND DUP2 AND PUSH4 selector
  selectorBytes ++
  [0x60, 0xe0, 0x1b, 0x02, 0x5f, 0x52, 0x60, 0x20,    -- 95 PUSH1 224 SHL MUL PUSH0 MSTORE PUSH1 32
   0x5f, 0xf3]                                        -- 103 PUSH0 RETURN

example : (templateList 2420 1345).length = templateLen := rfl

end QuillVerifierProof
