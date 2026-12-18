import QuillVerifierProof.Ops
import QuillVerifierProof.Template

/-!
# Decoding the template

`dK` gives the instruction, and its immediate, at offset `K` of the Quill Verifier's runtime code.
-/

namespace QuillVerifierProof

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
    decode code (.ofNat 21) = some (.Push .PUSH1, some (.ofNat 4, 1)) := by dec_tac 0x60, .Push .PUSH1

theorem d23 (hc : bl code = templateList sl pl ++ P) :
    decode code (.ofNat 23) = some (.CALLDATALOAD, none) := by dec_tac 0x35, .CALLDATALOAD

theorem d24 (hc : bl code = templateList sl pl ++ P) (hb : pl + sl + 64 < 2^16) :
    decode code (.ofNat 24) = some (.Push .PUSH2, some (.ofNat (pl + (32 + sl)), 2)) := by dec_tac 0x61, .Push .PUSH2

theorem d27 (hc : bl code = templateList sl pl ++ P) :
    decode code (.ofNat 27) = some (.MSTORE, none) := by dec_tac 0x52, .MSTORE

theorem d28 (hc : bl code = templateList sl pl ++ P) (hb : pl + sl + 64 < 2^16) :
    decode code (.ofNat 28) = some (.Push .PUSH2, some (.ofNat (32 + sl), 2)) := by dec_tac 0x61, .Push .PUSH2

theorem d31 (hc : bl code = templateList sl pl ++ P) :
    decode code (.ofNat 31) = some (.Push .PUSH1, some (.ofNat 36, 1)) := by dec_tac 0x60, .Push .PUSH1

theorem d33 (hc : bl code = templateList sl pl ++ P) :
    decode code (.ofNat 33) = some (.CALLDATALOAD, none) := by dec_tac 0x35, .CALLDATALOAD

theorem d34 (hc : bl code = templateList sl pl ++ P) :
    decode code (.ofNat 34) = some (.Push .PUSH1, some (.ofNat 4, 1)) := by dec_tac 0x60, .Push .PUSH1

theorem d36 (hc : bl code = templateList sl pl ++ P) :
    decode code (.ofNat 36) = some (.ADD, none) := by dec_tac 0x1, .ADD

theorem d37 (hc : bl code = templateList sl pl ++ P) (hb : pl + sl + 64 < 2^16) :
    decode code (.ofNat 37) = some (.Push .PUSH2, some (.ofNat pl, 2)) := by dec_tac 0x61, .Push .PUSH2

theorem d40 (hc : bl code = templateList sl pl ++ P) :
    decode code (.ofNat 40) = some (.CALLDATACOPY, none) := by dec_tac 0x37, .CALLDATACOPY

theorem d41 (hc : bl code = templateList sl pl ++ P) (hb : pl + sl + 64 < 2^16) :
    decode code (.ofNat 41) = some (.Push .PUSH2, some (.ofNat pl, 2)) := by dec_tac 0x61, .Push .PUSH2

theorem d44 (hc : bl code = templateList sl pl ++ P) :
    decode code (.ofNat 44) = some (.Push .PUSH1, some (.ofNat 105, 1)) := by dec_tac 0x60, .Push .PUSH1

theorem d46 (hc : bl code = templateList sl pl ++ P) :
    decode code (.ofNat 46) = some (.Push .PUSH0, none) := by dec_tac 0x5f, .Push .PUSH0

theorem d47 (hc : bl code = templateList sl pl ++ P) :
    decode code (.ofNat 47) = some (.CODECOPY, none) := by dec_tac 0x39, .CODECOPY

theorem d48 (hc : bl code = templateList sl pl ++ P) :
    decode code (.ofNat 48) = some (.Push .PUSH1, some (.ofNat 32, 1)) := by dec_tac 0x60, .Push .PUSH1

theorem d50 (hc : bl code = templateList sl pl ++ P) :
    decode code (.ofNat 50) = some (.Push .PUSH0, none) := by dec_tac 0x5f, .Push .PUSH0

theorem d51 (hc : bl code = templateList sl pl ++ P) (hb : pl + sl + 64 < 2^16) :
    decode code (.ofNat 51) = some (.Push .PUSH2, some (.ofNat (pl + (32 + sl) + 32), 2)) := by dec_tac 0x61, .Push .PUSH2

theorem d54 (hc : bl code = templateList sl pl ++ P) :
    decode code (.ofNat 54) = some (.Push .PUSH0, none) := by dec_tac 0x5f, .Push .PUSH0

theorem d55 (hc : bl code = templateList sl pl ++ P) :
    decode code (.ofNat 55) = some (.Push .PUSH20, some (.ofNat 0x1111111111111111111111111111111111111111, 20)) := by dec_tac 0x73, .Push .PUSH20

theorem d76 (hc : bl code = templateList sl pl ++ P) :
    decode code (.ofNat 76) = some (.GAS, none) := by dec_tac 0x5a, .GAS

theorem d77 (hc : bl code = templateList sl pl ++ P) :
    decode code (.ofNat 77) = some (.STATICCALL, none) := by dec_tac 0xfa, .STATICCALL

theorem d78 (hc : bl code = templateList sl pl ++ P) :
    decode code (.ofNat 78) = some (.Push .PUSH1, some (.ofNat 1, 1)) := by dec_tac 0x60, .Push .PUSH1

theorem d80 (hc : bl code = templateList sl pl ++ P) :
    decode code (.ofNat 80) = some (.Push .PUSH0, none) := by dec_tac 0x5f, .Push .PUSH0

theorem d81 (hc : bl code = templateList sl pl ++ P) :
    decode code (.ofNat 81) = some (.MLOAD, none) := by dec_tac 0x51, .MLOAD

theorem d82 (hc : bl code = templateList sl pl ++ P) :
    decode code (.ofNat 82) = some (.EQ, none) := by dec_tac 0x14, .EQ

theorem d83 (hc : bl code = templateList sl pl ++ P) :
    decode code (.ofNat 83) = some (.Push .PUSH1, some (.ofNat 32, 1)) := by dec_tac 0x60, .Push .PUSH1

theorem d85 (hc : bl code = templateList sl pl ++ P) :
    decode code (.ofNat 85) = some (.RETURNDATASIZE, none) := by dec_tac 0x3d, .RETURNDATASIZE

theorem d86 (hc : bl code = templateList sl pl ++ P) :
    decode code (.ofNat 86) = some (.EQ, none) := by dec_tac 0x14, .EQ

theorem d87 (hc : bl code = templateList sl pl ++ P) :
    decode code (.ofNat 87) = some (.AND, none) := by dec_tac 0x16, .AND

theorem d88 (hc : bl code = templateList sl pl ++ P) :
    decode code (.ofNat 88) = some (.DUP2, none) := by dec_tac 0x81, .DUP2

theorem d89 (hc : bl code = templateList sl pl ++ P) :
    decode code (.ofNat 89) = some (.AND, none) := by dec_tac 0x16, .AND

theorem d90 (hc : bl code = templateList sl pl ++ P) :
    decode code (.ofNat 90) = some (.Push .PUSH4, some (.ofNat 0x1626ba7e, 4)) := by dec_tac 0x63, .Push .PUSH4

theorem d95 (hc : bl code = templateList sl pl ++ P) :
    decode code (.ofNat 95) = some (.Push .PUSH1, some (.ofNat 224, 1)) := by dec_tac 0x60, .Push .PUSH1

theorem d97 (hc : bl code = templateList sl pl ++ P) :
    decode code (.ofNat 97) = some (.SHL, none) := by dec_tac 0x1b, .SHL

theorem d98 (hc : bl code = templateList sl pl ++ P) :
    decode code (.ofNat 98) = some (.MUL, none) := by dec_tac 0x2, .MUL

theorem d99 (hc : bl code = templateList sl pl ++ P) :
    decode code (.ofNat 99) = some (.Push .PUSH0, none) := by dec_tac 0x5f, .Push .PUSH0

theorem d100 (hc : bl code = templateList sl pl ++ P) :
    decode code (.ofNat 100) = some (.MSTORE, none) := by dec_tac 0x52, .MSTORE

theorem d101 (hc : bl code = templateList sl pl ++ P) :
    decode code (.ofNat 101) = some (.Push .PUSH1, some (.ofNat 32, 1)) := by dec_tac 0x60, .Push .PUSH1

theorem d103 (hc : bl code = templateList sl pl ++ P) :
    decode code (.ofNat 103) = some (.Push .PUSH0, none) := by dec_tac 0x5f, .Push .PUSH0

theorem d104 (hc : bl code = templateList sl pl ++ P) :
    decode code (.ofNat 104) = some (.RETURN, none) := by dec_tac 0xf3, .RETURN

end QuillVerifierProof
