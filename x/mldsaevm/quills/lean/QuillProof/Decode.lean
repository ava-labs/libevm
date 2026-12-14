import QuillProof.Ops
import QuillProof.Template

/-!
# Decoding the template

`dK` gives the instruction, and its immediate, at offset `K` of the Quill's runtime code.
-/

namespace QuillProof

open EvmYul EVM

theorem decode_eq (code : ByteArray) (pc : ℕ) (hpc : pc + 33 < 2^64) (b : UInt8) (op : Operation .EVM)
    (hb : (bl code)[pc]? = some b) (hp : parseInstr b = some op) :
    decode code (.ofNat pc) = some (op,
      if argOnNBytesOfInstr op == 0 then none
      else some (.ofNat (fromBytes' (((bl code).drop (pc+1)).take (argOnNBytesOfInstr op)).reverse),
        argOnNBytesOfInstr op)) := by
  have hn : argOnNBytesOfInstr op ≤ 32 := by
    unfold argOnNBytesOfInstr; split <;> omega
  unfold decode
  rw [toNat_ofNat_small (by omega), get?_eq, hb]
  simp only [Option.bind_eq_bind, Option.bind_some, Nat.succ_eq_add_one, hp]
  split
  · rfl
  · simp only [ByteArray.extract', uInt256OfByteArray]
    rw [if_pos (by simp; omega)]
    rw [show (code.extract (pc + 1) (pc + 1 + argOnNBytesOfInstr op)).data.toList
      = bl (code.extract (pc + 1) (pc + 1 + argOnNBytesOfInstr op)) from rfl, bl_extract, Nat.add_sub_cancel_left]

set_option hygiene false in
macro "dec_tac" b:term "," op:term : tactic => `(tactic| (
  rw [decode_eq _ _ (by norm_num) $b $op
    (by rw [hc]; simp [templateList, imm2, selectorBytes, precompileAddrBytes]) rfl, hc]
  simp [argOnNBytesOfInstr, templateList, imm2, selectorBytes, precompileAddrBytes]
  try first
    | rfl
    | (congr 1; simp [fromBytes', UInt8.toFin, UInt8.ofNat, UInt8.size]; omega)))

variable {sl pl : ℕ} {P : List UInt8} {code : ByteArray}

theorem d0 (hc : bl code = templateList sl pl ++ P) :
    decode code (.ofNat 0) = some (.Push .PUSH4, some (.ofNat 0x1626ba7e, 4)) := by dec_tac 0x63, .Push .PUSH4

theorem d5 (hc : bl code = templateList sl pl ++ P) :
    decode code (.ofNat 5) = some (.Push .PUSH0, none) := by dec_tac 0x5f, .Push .PUSH0

theorem d6 (hc : bl code = templateList sl pl ++ P) :
    decode code (.ofNat 6) = some (.CALLDATALOAD, none) := by dec_tac 0x35, .CALLDATALOAD

theorem d7 (hc : bl code = templateList sl pl ++ P) :
    decode code (.ofNat 7) = some (.Push .PUSH1, some (.ofNat 224, 1)) := by dec_tac 0x60, .Push .PUSH1

theorem d9 (hc : bl code = templateList sl pl ++ P) :
    decode code (.ofNat 9) = some (.SHR, none) := by dec_tac 0x1c, .SHR

theorem d10 (hc : bl code = templateList sl pl ++ P) :
    decode code (.ofNat 10) = some (.EQ, none) := by dec_tac 0x14, .EQ

theorem d11 (hc : bl code = templateList sl pl ++ P) :
    decode code (.ofNat 11) = some (.CALLVALUE, none) := by dec_tac 0x34, .CALLVALUE

theorem d12 (hc : bl code = templateList sl pl ++ P) :
    decode code (.ofNat 12) = some (.ISZERO, none) := by dec_tac 0x15, .ISZERO

theorem d13 (hc : bl code = templateList sl pl ++ P) :
    decode code (.ofNat 13) = some (.AND, none) := by dec_tac 0x16, .AND

theorem d14 (hc : bl code = templateList sl pl ++ P) :
    decode code (.ofNat 14) = some (.Push .PUSH1, some (.ofNat 20, 1)) := by dec_tac 0x60, .Push .PUSH1

theorem d16 (hc : bl code = templateList sl pl ++ P) :
    decode code (.ofNat 16) = some (.JUMPI, none) := by dec_tac 0x57, .JUMPI

theorem d17 (hc : bl code = templateList sl pl ++ P) :
    decode code (.ofNat 17) = some (.Push .PUSH0, none) := by dec_tac 0x5f, .Push .PUSH0

theorem d18 (hc : bl code = templateList sl pl ++ P) :
    decode code (.ofNat 18) = some (.Push .PUSH0, none) := by dec_tac 0x5f, .Push .PUSH0

theorem d19 (hc : bl code = templateList sl pl ++ P) :
    decode code (.ofNat 19) = some (.REVERT, none) := by dec_tac 0xfd, .REVERT

theorem d20 (hc : bl code = templateList sl pl ++ P) :
    decode code (.ofNat 20) = some (.JUMPDEST, none) := by dec_tac 0x5b, .JUMPDEST

theorem d21 (hc : bl code = templateList sl pl ++ P) :
    decode code (.ofNat 21) = some (.Push .PUSH1, some (.ofNat 36, 1)) := by dec_tac 0x60, .Push .PUSH1

theorem d23 (hc : bl code = templateList sl pl ++ P) :
    decode code (.ofNat 23) = some (.CALLDATALOAD, none) := by dec_tac 0x35, .CALLDATALOAD

theorem d24 (hc : bl code = templateList sl pl ++ P) :
    decode code (.ofNat 24) = some (.Push .PUSH1, some (.ofNat 36, 1)) := by dec_tac 0x60, .Push .PUSH1

theorem d26 (hc : bl code = templateList sl pl ++ P) :
    decode code (.ofNat 26) = some (.ADD, none) := by dec_tac 0x1, .ADD

theorem d27 (hc : bl code = templateList sl pl ++ P) (hb : pl + sl + 32 < 2^16) :
    decode code (.ofNat 27) = some (.Push .PUSH2, some (.ofNat sl, 2)) := by dec_tac 0x61, .Push .PUSH2

theorem d30 (hc : bl code = templateList sl pl ++ P) :
    decode code (.ofNat 30) = some (.Push .PUSH1, some (.ofNat 32, 1)) := by dec_tac 0x60, .Push .PUSH1

theorem d32 (hc : bl code = templateList sl pl ++ P) :
    decode code (.ofNat 32) = some (.DUP3, none) := by dec_tac 0x82, .DUP3

theorem d33 (hc : bl code = templateList sl pl ++ P) :
    decode code (.ofNat 33) = some (.SUB, none) := by dec_tac 0x3, .SUB

theorem d34 (hc : bl code = templateList sl pl ++ P) :
    decode code (.ofNat 34) = some (.CALLDATALOAD, none) := by dec_tac 0x35, .CALLDATALOAD

theorem d35 (hc : bl code = templateList sl pl ++ P) :
    decode code (.ofNat 35) = some (.EQ, none) := by dec_tac 0x14, .EQ

theorem d36 (hc : bl code = templateList sl pl ++ P) :
    decode code (.ofNat 36) = some (.Push .PUSH1, some (.ofNat 43, 1)) := by dec_tac 0x60, .Push .PUSH1

theorem d38 (hc : bl code = templateList sl pl ++ P) :
    decode code (.ofNat 38) = some (.JUMPI, none) := by dec_tac 0x57, .JUMPI

theorem d39 (hc : bl code = templateList sl pl ++ P) :
    decode code (.ofNat 39) = some (.Push .PUSH1, some (.ofNat 32, 1)) := by dec_tac 0x60, .Push .PUSH1

theorem d41 (hc : bl code = templateList sl pl ++ P) :
    decode code (.ofNat 41) = some (.Push .PUSH0, none) := by dec_tac 0x5f, .Push .PUSH0

theorem d42 (hc : bl code = templateList sl pl ++ P) :
    decode code (.ofNat 42) = some (.RETURN, none) := by dec_tac 0xf3, .RETURN

theorem d43 (hc : bl code = templateList sl pl ++ P) :
    decode code (.ofNat 43) = some (.JUMPDEST, none) := by dec_tac 0x5b, .JUMPDEST

theorem d44 (hc : bl code = templateList sl pl ++ P) :
    decode code (.ofNat 44) = some (.Push .PUSH1, some (.ofNat 4, 1)) := by dec_tac 0x60, .Push .PUSH1

theorem d46 (hc : bl code = templateList sl pl ++ P) :
    decode code (.ofNat 46) = some (.CALLDATALOAD, none) := by dec_tac 0x35, .CALLDATALOAD

theorem d47 (hc : bl code = templateList sl pl ++ P) (hb : pl + sl + 32 < 2^16) :
    decode code (.ofNat 47) = some (.Push .PUSH2, some (.ofNat (pl + sl), 2)) := by dec_tac 0x61, .Push .PUSH2

theorem d50 (hc : bl code = templateList sl pl ++ P) :
    decode code (.ofNat 50) = some (.MSTORE, none) := by dec_tac 0x52, .MSTORE

theorem d51 (hc : bl code = templateList sl pl ++ P) (hb : pl + sl + 32 < 2^16) :
    decode code (.ofNat 51) = some (.Push .PUSH2, some (.ofNat sl, 2)) := by dec_tac 0x61, .Push .PUSH2

theorem d54 (hc : bl code = templateList sl pl ++ P) :
    decode code (.ofNat 54) = some (.DUP2, none) := by dec_tac 0x81, .DUP2

theorem d55 (hc : bl code = templateList sl pl ++ P) (hb : pl + sl + 32 < 2^16) :
    decode code (.ofNat 55) = some (.Push .PUSH2, some (.ofNat pl, 2)) := by dec_tac 0x61, .Push .PUSH2

theorem d58 (hc : bl code = templateList sl pl ++ P) :
    decode code (.ofNat 58) = some (.CALLDATACOPY, none) := by dec_tac 0x37, .CALLDATACOPY

theorem d59 (hc : bl code = templateList sl pl ++ P) (hb : pl + sl + 32 < 2^16) :
    decode code (.ofNat 59) = some (.Push .PUSH2, some (.ofNat pl, 2)) := by dec_tac 0x61, .Push .PUSH2

theorem d62 (hc : bl code = templateList sl pl ++ P) :
    decode code (.ofNat 62) = some (.Push .PUSH1, some (.ofNat 123, 1)) := by dec_tac 0x60, .Push .PUSH1

theorem d64 (hc : bl code = templateList sl pl ++ P) :
    decode code (.ofNat 64) = some (.Push .PUSH0, none) := by dec_tac 0x5f, .Push .PUSH0

theorem d65 (hc : bl code = templateList sl pl ++ P) :
    decode code (.ofNat 65) = some (.CODECOPY, none) := by dec_tac 0x39, .CODECOPY

theorem d66 (hc : bl code = templateList sl pl ++ P) :
    decode code (.ofNat 66) = some (.Push .PUSH1, some (.ofNat 32, 1)) := by dec_tac 0x60, .Push .PUSH1

theorem d68 (hc : bl code = templateList sl pl ++ P) :
    decode code (.ofNat 68) = some (.Push .PUSH0, none) := by dec_tac 0x5f, .Push .PUSH0

theorem d69 (hc : bl code = templateList sl pl ++ P) (hb : pl + sl + 32 < 2^16) :
    decode code (.ofNat 69) = some (.Push .PUSH2, some (.ofNat (pl + sl + 32), 2)) := by dec_tac 0x61, .Push .PUSH2

theorem d72 (hc : bl code = templateList sl pl ++ P) :
    decode code (.ofNat 72) = some (.Push .PUSH0, none) := by dec_tac 0x5f, .Push .PUSH0

theorem d73 (hc : bl code = templateList sl pl ++ P) :
    decode code (.ofNat 73) = some (.Push .PUSH20, some (.ofNat 0x1111111111111111111111111111111111111111, 20)) := by dec_tac 0x73, .Push .PUSH20

theorem d94 (hc : bl code = templateList sl pl ++ P) :
    decode code (.ofNat 94) = some (.GAS, none) := by dec_tac 0x5a, .GAS

theorem d95 (hc : bl code = templateList sl pl ++ P) :
    decode code (.ofNat 95) = some (.STATICCALL, none) := by dec_tac 0xfa, .STATICCALL

theorem d96 (hc : bl code = templateList sl pl ++ P) :
    decode code (.ofNat 96) = some (.Push .PUSH1, some (.ofNat 1, 1)) := by dec_tac 0x60, .Push .PUSH1

theorem d98 (hc : bl code = templateList sl pl ++ P) :
    decode code (.ofNat 98) = some (.Push .PUSH0, none) := by dec_tac 0x5f, .Push .PUSH0

theorem d99 (hc : bl code = templateList sl pl ++ P) :
    decode code (.ofNat 99) = some (.MLOAD, none) := by dec_tac 0x51, .MLOAD

theorem d100 (hc : bl code = templateList sl pl ++ P) :
    decode code (.ofNat 100) = some (.EQ, none) := by dec_tac 0x14, .EQ

theorem d101 (hc : bl code = templateList sl pl ++ P) :
    decode code (.ofNat 101) = some (.Push .PUSH1, some (.ofNat 32, 1)) := by dec_tac 0x60, .Push .PUSH1

theorem d103 (hc : bl code = templateList sl pl ++ P) :
    decode code (.ofNat 103) = some (.RETURNDATASIZE, none) := by dec_tac 0x3d, .RETURNDATASIZE

theorem d104 (hc : bl code = templateList sl pl ++ P) :
    decode code (.ofNat 104) = some (.EQ, none) := by dec_tac 0x14, .EQ

theorem d105 (hc : bl code = templateList sl pl ++ P) :
    decode code (.ofNat 105) = some (.AND, none) := by dec_tac 0x16, .AND

theorem d106 (hc : bl code = templateList sl pl ++ P) :
    decode code (.ofNat 106) = some (.DUP2, none) := by dec_tac 0x81, .DUP2

theorem d107 (hc : bl code = templateList sl pl ++ P) :
    decode code (.ofNat 107) = some (.AND, none) := by dec_tac 0x16, .AND

theorem d108 (hc : bl code = templateList sl pl ++ P) :
    decode code (.ofNat 108) = some (.Push .PUSH4, some (.ofNat 0x1626ba7e, 4)) := by dec_tac 0x63, .Push .PUSH4

theorem d113 (hc : bl code = templateList sl pl ++ P) :
    decode code (.ofNat 113) = some (.Push .PUSH1, some (.ofNat 224, 1)) := by dec_tac 0x60, .Push .PUSH1

theorem d115 (hc : bl code = templateList sl pl ++ P) :
    decode code (.ofNat 115) = some (.SHL, none) := by dec_tac 0x1b, .SHL

theorem d116 (hc : bl code = templateList sl pl ++ P) :
    decode code (.ofNat 116) = some (.MUL, none) := by dec_tac 0x2, .MUL

theorem d117 (hc : bl code = templateList sl pl ++ P) :
    decode code (.ofNat 117) = some (.Push .PUSH0, none) := by dec_tac 0x5f, .Push .PUSH0

theorem d118 (hc : bl code = templateList sl pl ++ P) :
    decode code (.ofNat 118) = some (.MSTORE, none) := by dec_tac 0x52, .MSTORE

theorem d119 (hc : bl code = templateList sl pl ++ P) :
    decode code (.ofNat 119) = some (.Push .PUSH1, some (.ofNat 32, 1)) := by dec_tac 0x60, .Push .PUSH1

theorem d121 (hc : bl code = templateList sl pl ++ P) :
    decode code (.ofNat 121) = some (.Push .PUSH0, none) := by dec_tac 0x5f, .Push .PUSH0

theorem d122 (hc : bl code = templateList sl pl ++ P) :
    decode code (.ofNat 122) = some (.RETURN, none) := by dec_tac 0xf3, .RETURN

end QuillProof
