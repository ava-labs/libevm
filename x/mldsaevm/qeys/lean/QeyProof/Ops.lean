import QeyProof.Exec

/-!
# Effects of individual instructions

`Holds I s pc stk M rd` tracks the parts of an `EVM.State` that the Qey uses. Each
lemma gives the `Holds` after one instruction, from that before it.
-/

namespace QeyProof

open EvmYul EVM

theorem ofNat_add (a b : ℕ) : UInt256.ofNat a + UInt256.ofNat b = UInt256.ofNat (a + b) := by
  show UInt256.add _ _ = _
  simp only [UInt256.add, UInt256.ofNat, Id.run]
  congr 1
  ext
  simp [Fin.val_add, Fin.ofNat]

@[simp] theorem toNat_ofNat_small {n : ℕ} (h : n < 2^64) : (UInt256.ofNat n).toNat = n := by
  simp [UInt256.toNat, UInt256.ofNat, Id.run, Fin.ofNat, UInt256.size]
  omega

theorem u256_beq (a b : UInt256) : (a == b) = decide (a = b) := by
  obtain ⟨a⟩ := a; obtain ⟨b⟩ := b
  show (a == b) = _
  by_cases h : a = b
  · subst h; simp
  · simp [h]

structure Holds (I : ExecutionEnv .EVM) (s : EVM.State) (pc : ℕ) (stk : List UInt256)
    (M : ℕ → UInt8) (rd : ByteArray) : Prop where
  env : s.executionEnv = I
  pc : s.pc = .ofNat pc
  stack : s.stack = stk
  mem : ∀ i, pv (bl s.memory) i = M i
  memLen : (bl s.memory).length < 2^16
  rd : s.returnData = rd

set_option hygiene false in
/-- Destructure `s` and `Holds`, then evaluate the step. -/
macro "op_start" : tactic => `(tactic| (
  obtain ⟨hI, hpc, hstk, hM, hlen, hrd⟩ := hH
  obtain ⟨⟨ts, ms⟩, pc', stack', el⟩ := s
  simp only at hI hpc hstk hM hlen hrd
  subst hI hpc hstk hrd
  cases h))

theorem op_add {I s s' pc a b stk M rd f c g} (hH : Holds I s pc (a :: b :: stk) M rd)
    (h : EVM.step (f+1) c (some (.ADD, none)) { s with gasAvailable := g } = .ok s') :
    Holds I s' (pc + 1) ((a + b) :: stk) M rd := by
  op_start
  exact ⟨rfl, ofNat_add _ _, rfl, hM, hlen, rfl⟩

theorem op_sub {I s s' pc a b stk M rd f c g} (hH : Holds I s pc (a :: b :: stk) M rd)
    (h : EVM.step (f+1) c (some (.SUB, none)) { s with gasAvailable := g } = .ok s') :
    Holds I s' (pc + 1) ((a - b) :: stk) M rd := by
  op_start
  exact ⟨rfl, ofNat_add _ _, rfl, hM, hlen, rfl⟩

theorem op_mul {I s s' pc a b stk M rd f c g} (hH : Holds I s pc (a :: b :: stk) M rd)
    (h : EVM.step (f+1) c (some (.MUL, none)) { s with gasAvailable := g } = .ok s') :
    Holds I s' (pc + 1) ((a * b) :: stk) M rd := by
  op_start
  exact ⟨rfl, ofNat_add _ _, rfl, hM, hlen, rfl⟩

theorem op_eq {I s s' pc a b stk M rd f c g} (hH : Holds I s pc (a :: b :: stk) M rd)
    (h : EVM.step (f+1) c (some (.EQ, none)) { s with gasAvailable := g } = .ok s') :
    Holds I s' (pc + 1) ((UInt256.eq a b) :: stk) M rd := by
  op_start
  exact ⟨rfl, ofNat_add _ _, rfl, hM, hlen, rfl⟩

theorem op_and {I s s' pc a b stk M rd f c g} (hH : Holds I s pc (a :: b :: stk) M rd)
    (h : EVM.step (f+1) c (some (.AND, none)) { s with gasAvailable := g } = .ok s') :
    Holds I s' (pc + 1) ((UInt256.land a b) :: stk) M rd := by
  op_start
  exact ⟨rfl, ofNat_add _ _, rfl, hM, hlen, rfl⟩

theorem op_shr {I s s' pc a b stk M rd f c g} (hH : Holds I s pc (a :: b :: stk) M rd)
    (h : EVM.step (f+1) c (some (.SHR, none)) { s with gasAvailable := g } = .ok s') :
    Holds I s' (pc + 1) ((UInt256.shiftRight b a) :: stk) M rd := by
  op_start
  exact ⟨rfl, ofNat_add _ _, rfl, hM, hlen, rfl⟩

theorem op_shl {I s s' pc a b stk M rd f c g} (hH : Holds I s pc (a :: b :: stk) M rd)
    (h : EVM.step (f+1) c (some (.SHL, none)) { s with gasAvailable := g } = .ok s') :
    Holds I s' (pc + 1) ((UInt256.shiftLeft b a) :: stk) M rd := by
  op_start
  exact ⟨rfl, ofNat_add _ _, rfl, hM, hlen, rfl⟩

theorem op_iszero {I s s' pc a stk M rd f c g} (hH : Holds I s pc (a :: stk) M rd)
    (h : EVM.step (f+1) c (some (.ISZERO, none)) { s with gasAvailable := g } = .ok s') :
    Holds I s' (pc + 1) (UInt256.isZero a :: stk) M rd := by
  op_start
  exact ⟨rfl, ofNat_add _ _, rfl, hM, hlen, rfl⟩

theorem op_callvalue {I s s' pc stk M rd f c g} (hH : Holds I s pc stk M rd)
    (h : EVM.step (f+1) c (some (.CALLVALUE, none)) { s with gasAvailable := g } = .ok s') :
    Holds I s' (pc + 1) (I.weiValue :: stk) M rd := by
  op_start
  exact ⟨rfl, ofNat_add _ _, rfl, hM, hlen, rfl⟩

theorem op_calldataload {I s s' pc a stk M rd f c g} (hH : Holds I s pc (a :: stk) M rd)
    (h : EVM.step (f+1) c (some (.CALLDATALOAD, none)) { s with gasAvailable := g } = .ok s') :
    Holds I s' (pc + 1) (uInt256OfByteArray (I.calldata.readBytes a.toNat 32) :: stk) M rd := by
  op_start
  exact ⟨rfl, ofNat_add _ _, rfl, hM, hlen, rfl⟩

theorem op_gas {I s s' pc stk M rd f c g} (hH : Holds I s pc stk M rd)
    (h : EVM.step (f+1) c (some (.GAS, none)) { s with gasAvailable := g } = .ok s') :
    ∃ x, Holds I s' (pc + 1) (x :: stk) M rd := by
  op_start
  exact ⟨_, rfl, ofNat_add _ _, rfl, hM, hlen, rfl⟩

theorem op_returndatasize {I s s' pc stk M rd f c g} (hH : Holds I s pc stk M rd)
    (h : EVM.step (f+1) c (some (.RETURNDATASIZE, none)) { s with gasAvailable := g } = .ok s') :
    Holds I s' (pc + 1) (UInt256.ofNat rd.size :: stk) M rd := by
  op_start
  exact ⟨rfl, ofNat_add _ _, rfl, hM, hlen, rfl⟩

theorem op_mload {I s s' pc a stk M rd f c g} (hH : Holds I s pc (a :: stk) M rd)
    (h : EVM.step (f+1) c (some (.MLOAD, none)) { s with gasAvailable := g } = .ok s') :
    ∃ x, Holds I s' (pc + 1) (x :: stk) M rd := by
  op_start
  exact ⟨_, rfl, ofNat_add _ _, rfl, hM, hlen, rfl⟩

theorem op_jumpdest {I s s' pc stk M rd f c g} (hH : Holds I s pc stk M rd)
    (h : EVM.step (f+1) c (some (.JUMPDEST, none)) { s with gasAvailable := g } = .ok s') :
    Holds I s' (pc + 1) stk M rd := by
  op_start
  exact ⟨rfl, ofNat_add _ _, rfl, hM, hlen, rfl⟩

theorem op_dup2 {I s s' pc a b stk M rd f c g} (hH : Holds I s pc (a :: b :: stk) M rd)
    (h : EVM.step (f+1) c (some (.DUP2, none)) { s with gasAvailable := g } = .ok s') :
    Holds I s' (pc + 1) (b :: a :: b :: stk) M rd := by
  op_start
  exact ⟨rfl, ofNat_add _ _, rfl, hM, hlen, rfl⟩

theorem op_dup3 {I s s' pc a b d stk M rd f c g} (hH : Holds I s pc (a :: b :: d :: stk) M rd)
    (h : EVM.step (f+1) c (some (.DUP3, none)) { s with gasAvailable := g } = .ok s') :
    Holds I s' (pc + 1) (d :: a :: b :: d :: stk) M rd := by
  op_start
  exact ⟨rfl, ofNat_add _ _, rfl, hM, hlen, rfl⟩

theorem op_push0 {I s s' pc stk M rd f c g} (hH : Holds I s pc stk M rd)
    (h : EVM.step (f+1) c (some (.Push .PUSH0, none)) { s with gasAvailable := g } = .ok s') :
    Holds I s' (pc + 1) (⟨0⟩ :: stk) M rd := by
  op_start
  exact ⟨rfl, ofNat_add _ _, rfl, hM, hlen, rfl⟩

theorem op_push {I s s' pc stk M rd f c g p v n} (hp : p ≠ .PUSH0) (hH : Holds I s pc stk M rd)
    (h : EVM.step (f+1) c (some (.Push p, some (v, n))) { s with gasAvailable := g } = .ok s') :
    Holds I s' (pc + (n + 1)) (v :: stk) M rd := by
  cases p <;> first | exact absurd rfl hp | (op_start; exact ⟨rfl, ofNat_add _ _, rfl, hM, hlen, rfl⟩)

theorem op_jumpi {I s s' pc a b stk M rd f c g} {dest : ℕ} (hd : a = UInt256.ofNat dest)
    (hH : Holds I s pc (a :: b :: stk) M rd)
    (h : EVM.step (f+1) c (some (.JUMPI, none)) { s with gasAvailable := g } = .ok s') :
    Holds I s' (if b ≠ ⟨0⟩ then dest else pc + 1) stk M rd := by
  op_start
  subst hd
  refine ⟨rfl, ?_, rfl, hM, hlen, rfl⟩
  by_cases hb : b = ⟨0⟩
  · subst hb; simp [bne, u256_beq]; exact ofNat_add _ _
  · simp [bne, u256_beq, hb]

/-- Memory after writing `len` bytes of `src` from `sa`, to `da`. -/
def wmem (M : ℕ → UInt8) (src : List UInt8) (sa da len : ℕ) : ℕ → UInt8 :=
  fun i => if da ≤ i ∧ i < da + len then pv src (sa + (i - da)) else M i

theorem op_mstore {I s s' pc a v stk M rd f c g} (hH : Holds I s pc (a :: v :: stk) M rd)
    (ha : a.toNat + 32 < 2^16)
    (h : EVM.step (f+1) c (some (.MSTORE, none)) { s with gasAvailable := g } = .ok s') :
    Holds I s' (pc + 1) stk (wmem M (bl v.toByteArray) 0 a.toNat 32) rd := by
  op_start
  refine ⟨rfl, ofNat_add _ _, rfl, ?_, ?_, rfl⟩
  · intro i
    dsimp only [EVM.State.replaceStackAndIncrPC, EVM.State.incrPC, MachineState.mstore, MachineState.writeWord,
      writeBytes, SharedState.calldatacopy, SharedState.codeCopy]
    rw [pv_write _ _ _ _ _ _ (by omega) (by omega) (by omega)]
    simp only [wmem, hM]
  · dsimp only [EVM.State.replaceStackAndIncrPC, EVM.State.incrPC, MachineState.mstore, MachineState.writeWord,
      writeBytes, SharedState.calldatacopy, SharedState.codeCopy]
    have := length_write v.toByteArray ms.memory 0 a.toNat 32 (by omega) (by omega) (by omega)
    omega

theorem op_calldatacopy {I s s' pc a b n stk M rd f c g} (hH : Holds I s pc (a :: b :: n :: stk) M rd)
    (ha : a.toNat + n.toNat < 2^16)
    (h : EVM.step (f+1) c (some (.CALLDATACOPY, none)) { s with gasAvailable := g } = .ok s') :
    Holds I s' (pc + 1) stk (wmem M (bl I.calldata) b.toNat a.toNat n.toNat) rd := by
  op_start
  refine ⟨rfl, ofNat_add _ _, rfl, ?_, ?_, rfl⟩
  · intro i
    dsimp only [EVM.State.replaceStackAndIncrPC, EVM.State.incrPC, MachineState.mstore, MachineState.writeWord,
      writeBytes, SharedState.calldatacopy, SharedState.codeCopy]
    rw [pv_write _ _ _ _ _ _ (by omega) (by omega) (by omega)]
    simp only [wmem, hM]
  · dsimp only [EVM.State.replaceStackAndIncrPC, EVM.State.incrPC, MachineState.mstore, MachineState.writeWord,
      writeBytes, SharedState.calldatacopy, SharedState.codeCopy]
    have := length_write ts.executionEnv.calldata ms.memory b.toNat a.toNat n.toNat
      (by omega) (by omega) (by omega)
    omega

theorem op_codecopy {I s s' pc a b n stk M rd f c g} (hH : Holds I s pc (a :: b :: n :: stk) M rd)
    (ha : a.toNat + n.toNat < 2^16)
    (h : EVM.step (f+1) c (some (.CODECOPY, none)) { s with gasAvailable := g } = .ok s') :
    Holds I s' (pc + 1) stk (wmem M (bl I.code) b.toNat a.toNat n.toNat) rd := by
  op_start
  refine ⟨rfl, ofNat_add _ _, rfl, ?_, ?_, rfl⟩
  · intro i
    dsimp only [EVM.State.replaceStackAndIncrPC, EVM.State.incrPC, MachineState.mstore, MachineState.writeWord,
      writeBytes, SharedState.calldatacopy, SharedState.codeCopy]
    rw [pv_write _ _ _ _ _ _ (by omega) (by omega) (by omega)]
    simp only [wmem, hM]
  · dsimp only [EVM.State.replaceStackAndIncrPC, EVM.State.incrPC, MachineState.mstore, MachineState.writeWord,
      writeBytes, SharedState.calldatacopy, SharedState.codeCopy]
    have := length_write ts.executionEnv.code ms.memory b.toNat a.toNat n.toNat
      (by omega) (by omega) (by omega)
    omega

theorem op_return {I s s' pc a n stk M rd f c g} (hH : Holds I s pc (a :: n :: stk) M rd)
    (hn : n.toNat < 2^32)
    (h : EVM.step (f+1) c (some (.RETURN, none)) { s with gasAvailable := g } = .ok s') :
    bl s'.H_return = (List.range n.toNat).map fun k => M (a.toNat + k) := by
  op_start
  show bl (ByteArray.readWithPadding _ _ _) = _
  rw [bl_readWithPadding _ _ _ hn]
  simp [slice, hM]

theorem op_revert {I s s' pc a n stk M rd f c g} (hH : Holds I s pc (a :: n :: stk) M rd)
    (hn : n.toNat < 2^32)
    (h : EVM.step (f+1) c (some (.REVERT, none)) { s with gasAvailable := g } = .ok s') :
    bl s'.H_return = (List.range n.toNat).map fun k => M (a.toNat + k) := by
  op_start
  show bl (ByteArray.readWithPadding _ _ _) = _
  rw [bl_readWithPadding _ _ _ hn]
  simp [slice, hM]

end QeyProof
