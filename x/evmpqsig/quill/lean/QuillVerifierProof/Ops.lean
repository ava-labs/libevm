import QuillVerifierProof.Exec

/-!
# Effects of individual instructions

`Holds I s pc stk M rd` tracks the parts of an `EVM.State` that the Quill Verifier uses. Each
lemma gives the `Holds` after one instruction, from that before it.
-/

namespace QuillVerifierProof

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
  aw : (bl s.memory).length ≤ 32 * s.activeWords.toNat ∧ s.activeWords.toNat ≤ 2^11
  rd : s.returnData = rd

set_option hygiene false in
/-- Destructure `s` and `Holds`, then evaluate the step. -/
macro "op_start" : tactic => `(tactic| (
  obtain ⟨hI, hpc, hstk, hM, hlen, haw, hrd⟩ := hH
  obtain ⟨⟨ts, ms⟩, pc', stack', el⟩ := s
  simp only at hI hpc hstk hM hlen haw hrd
  subst hI hpc hstk hrd
  cases h))

theorem op_add {I s s' pc a b stk M rd f c g} (hH : Holds I s pc (a :: b :: stk) M rd)
    (h : EVM.step (f+1) c (some (.ADD, none)) { s with gasAvailable := g } = .ok s') :
    Holds I s' (pc + 1) ((a + b) :: stk) M rd := by
  op_start
  exact ⟨rfl, ofNat_add _ _, rfl, hM, hlen, haw, rfl⟩

theorem op_sub {I s s' pc a b stk M rd f c g} (hH : Holds I s pc (a :: b :: stk) M rd)
    (h : EVM.step (f+1) c (some (.SUB, none)) { s with gasAvailable := g } = .ok s') :
    Holds I s' (pc + 1) ((a - b) :: stk) M rd := by
  op_start
  exact ⟨rfl, ofNat_add _ _, rfl, hM, hlen, haw, rfl⟩

theorem op_mul {I s s' pc a b stk M rd f c g} (hH : Holds I s pc (a :: b :: stk) M rd)
    (h : EVM.step (f+1) c (some (.MUL, none)) { s with gasAvailable := g } = .ok s') :
    Holds I s' (pc + 1) ((a * b) :: stk) M rd := by
  op_start
  exact ⟨rfl, ofNat_add _ _, rfl, hM, hlen, haw, rfl⟩

theorem op_eq {I s s' pc a b stk M rd f c g} (hH : Holds I s pc (a :: b :: stk) M rd)
    (h : EVM.step (f+1) c (some (.EQ, none)) { s with gasAvailable := g } = .ok s') :
    Holds I s' (pc + 1) ((UInt256.eq a b) :: stk) M rd := by
  op_start
  exact ⟨rfl, ofNat_add _ _, rfl, hM, hlen, haw, rfl⟩

theorem op_and {I s s' pc a b stk M rd f c g} (hH : Holds I s pc (a :: b :: stk) M rd)
    (h : EVM.step (f+1) c (some (.AND, none)) { s with gasAvailable := g } = .ok s') :
    Holds I s' (pc + 1) ((UInt256.land a b) :: stk) M rd := by
  op_start
  exact ⟨rfl, ofNat_add _ _, rfl, hM, hlen, haw, rfl⟩

theorem op_shr {I s s' pc a b stk M rd f c g} (hH : Holds I s pc (a :: b :: stk) M rd)
    (h : EVM.step (f+1) c (some (.SHR, none)) { s with gasAvailable := g } = .ok s') :
    Holds I s' (pc + 1) ((UInt256.shiftRight b a) :: stk) M rd := by
  op_start
  exact ⟨rfl, ofNat_add _ _, rfl, hM, hlen, haw, rfl⟩

theorem op_shl {I s s' pc a b stk M rd f c g} (hH : Holds I s pc (a :: b :: stk) M rd)
    (h : EVM.step (f+1) c (some (.SHL, none)) { s with gasAvailable := g } = .ok s') :
    Holds I s' (pc + 1) ((UInt256.shiftLeft b a) :: stk) M rd := by
  op_start
  exact ⟨rfl, ofNat_add _ _, rfl, hM, hlen, haw, rfl⟩

theorem op_iszero {I s s' pc a stk M rd f c g} (hH : Holds I s pc (a :: stk) M rd)
    (h : EVM.step (f+1) c (some (.ISZERO, none)) { s with gasAvailable := g } = .ok s') :
    Holds I s' (pc + 1) (UInt256.isZero a :: stk) M rd := by
  op_start
  exact ⟨rfl, ofNat_add _ _, rfl, hM, hlen, haw, rfl⟩

theorem op_callvalue {I s s' pc stk M rd f c g} (hH : Holds I s pc stk M rd)
    (h : EVM.step (f+1) c (some (.CALLVALUE, none)) { s with gasAvailable := g } = .ok s') :
    Holds I s' (pc + 1) (I.weiValue :: stk) M rd := by
  op_start
  exact ⟨rfl, ofNat_add _ _, rfl, hM, hlen, haw, rfl⟩

theorem op_calldataload {I s s' pc a stk M rd f c g} (hH : Holds I s pc (a :: stk) M rd)
    (h : EVM.step (f+1) c (some (.CALLDATALOAD, none)) { s with gasAvailable := g } = .ok s') :
    Holds I s' (pc + 1) (uInt256OfByteArray (I.calldata.readBytes a.toNat 32) :: stk) M rd := by
  op_start
  exact ⟨rfl, ofNat_add _ _, rfl, hM, hlen, haw, rfl⟩

theorem op_gas {I s s' pc stk M rd f c g} (hH : Holds I s pc stk M rd)
    (h : EVM.step (f+1) c (some (.GAS, none)) { s with gasAvailable := g } = .ok s') :
    ∃ x, Holds I s' (pc + 1) (x :: stk) M rd := by
  op_start
  exact ⟨_, rfl, ofNat_add _ _, rfl, hM, hlen, haw, rfl⟩

theorem op_returndatasize {I s s' pc stk M rd f c g} (hH : Holds I s pc stk M rd)
    (h : EVM.step (f+1) c (some (.RETURNDATASIZE, none)) { s with gasAvailable := g } = .ok s') :
    Holds I s' (pc + 1) (UInt256.ofNat rd.size :: stk) M rd := by
  op_start
  exact ⟨rfl, ofNat_add _ _, rfl, hM, hlen, haw, rfl⟩

theorem M_bound (w f l L L' : ℕ) (hw : L ≤ 32 * w ∧ w ≤ 2^11) (hfl : f + l < 2^16) (hl : 0 < l)
    (hL : L' ≤ max L (f + l)) :
    L' ≤ 32 * (UInt256.ofNat (MachineState.M w f l)).toNat ∧ (UInt256.ofNat (MachineState.M w f l)).toNat ≤ 2^11 := by
  unfold MachineState.M
  split
  · omega
  · rw [toNat_ofNat_small (by simp only [Nat.max_def]; split <;> omega)]
    simp only [Nat.max_def] at hL ⊢; split at hL <;> split <;> omega

theorem fromBytes_zeros (n : ℕ) : fromBytes' (List.replicate n 0) = 0 := by
  induction n with
  | zero => rfl
  | succ n ih => simp [List.replicate_succ, fromBytes', ih]

theorem lookupMemory_eq (ms : MachineState) (a : UInt256) (M : ℕ → UInt8)
    (hM : ∀ i, pv (bl ms.memory) i = M i)
    (haw : (bl ms.memory).length ≤ 32 * ms.activeWords.toNat ∧ ms.activeWords.toNat ≤ 2^11)
    (ha : a.toNat + 32 < 2^16) :
    ms.lookupMemory a = .ofNat (fromBytesBigEndian ((List.range 32).map fun k => M (a.toNat + k))) := by
  have hw : ∀ w : UInt256, w.toNat ≤ 2^11 → (w * ⟨32⟩).toNat = 32 * w.toNat := by
    intro ⟨⟨w, _⟩⟩ h
    simp only [UInt256.toNat] at h ⊢
    show (w * 32) % _ = _
    rw [Nat.mod_eq_of_lt (by simp [UInt256.size]; omega)]; omega
  have hw := hw _ haw.2
  unfold MachineState.lookupMemory
  split
  · rename_i h
    have hge : (bl ms.memory).length ≤ a.toNat := by
      rcases h with h | h
      · simpa using h
      · have : (ms.activeWords * ⟨32⟩).toNat ≤ a.toNat := h
        omega
    have : (List.range 32).map (fun k => M (a.toNat + k)) = List.replicate 32 0 := by
      apply List.ext_getElem (by simp)
      intro i h1 _
      simp only [List.getElem_map, List.getElem_range, List.getElem_replicate, ← hM]
      exact pv_of_ge (by omega)
    rw [this]
    simp [fromBytesBigEndian]
    rfl
  · simp only [fromByteArrayBigEndian, toList_eq]
    rw [show (ms.memory.readWithPadding a.toNat 32).data.toList = bl (ms.memory.readWithPadding a.toNat 32) from rfl,
      bl_readWithPadding _ _ _ (by norm_num)]
    simp only [slice, hM]

theorem op_mload {I s s' pc a stk M rd f c g} (hH : Holds I s pc (a :: stk) M rd)
    (ha : a.toNat + 32 < 2^16)
    (h : EVM.step (f+1) c (some (.MLOAD, none)) { s with gasAvailable := g } = .ok s') :
    Holds I s' (pc + 1) (.ofNat (fromBytesBigEndian ((List.range 32).map fun k => M (a.toNat + k))) :: stk)
      M rd := by
  op_start
  refine ⟨rfl, ofNat_add _ _, ?_, hM, hlen, ?_, rfl⟩
  · dsimp only [EVM.State.replaceStackAndIncrPC, EVM.State.incrPC, MachineState.mload]
    refine congrArg (· :: stk) ?_
    exact lookupMemory_eq _ a M hM haw ha
  · dsimp only [EVM.State.replaceStackAndIncrPC, EVM.State.incrPC, MachineState.mload]
    exact M_bound _ _ _ _ _ haw (by omega) (by omega) (by omega)

theorem op_jumpdest {I s s' pc stk M rd f c g} (hH : Holds I s pc stk M rd)
    (h : EVM.step (f+1) c (some (.JUMPDEST, none)) { s with gasAvailable := g } = .ok s') :
    Holds I s' (pc + 1) stk M rd := by
  op_start
  exact ⟨rfl, ofNat_add _ _, rfl, hM, hlen, haw, rfl⟩

theorem op_dup2 {I s s' pc a b stk M rd f c g} (hH : Holds I s pc (a :: b :: stk) M rd)
    (h : EVM.step (f+1) c (some (.DUP2, none)) { s with gasAvailable := g } = .ok s') :
    Holds I s' (pc + 1) (b :: a :: b :: stk) M rd := by
  op_start
  exact ⟨rfl, ofNat_add _ _, rfl, hM, hlen, haw, rfl⟩

theorem op_dup3 {I s s' pc a b d stk M rd f c g} (hH : Holds I s pc (a :: b :: d :: stk) M rd)
    (h : EVM.step (f+1) c (some (.DUP3, none)) { s with gasAvailable := g } = .ok s') :
    Holds I s' (pc + 1) (d :: a :: b :: d :: stk) M rd := by
  op_start
  exact ⟨rfl, ofNat_add _ _, rfl, hM, hlen, haw, rfl⟩

theorem op_push0 {I s s' pc stk M rd f c g} (hH : Holds I s pc stk M rd)
    (h : EVM.step (f+1) c (some (.Push .PUSH0, none)) { s with gasAvailable := g } = .ok s') :
    Holds I s' (pc + 1) (⟨0⟩ :: stk) M rd := by
  op_start
  exact ⟨rfl, ofNat_add _ _, rfl, hM, hlen, haw, rfl⟩

theorem op_push {I s s' pc stk M rd f c g p v n} (hp : p ≠ .PUSH0) (hH : Holds I s pc stk M rd)
    (h : EVM.step (f+1) c (some (.Push p, some (v, n))) { s with gasAvailable := g } = .ok s') :
    Holds I s' (pc + (n + 1)) (v :: stk) M rd := by
  cases p <;> first | exact absurd rfl hp | (op_start; exact ⟨rfl, ofNat_add _ _, rfl, hM, hlen, haw, rfl⟩)

theorem op_jumpi {I s s' pc a b stk M rd f c g} {dest : ℕ} (hd : a = UInt256.ofNat dest)
    (hH : Holds I s pc (a :: b :: stk) M rd)
    (h : EVM.step (f+1) c (some (.JUMPI, none)) { s with gasAvailable := g } = .ok s') :
    Holds I s' (if b ≠ ⟨0⟩ then dest else pc + 1) stk M rd := by
  op_start
  subst hd
  refine ⟨rfl, ?_, rfl, hM, hlen, haw, rfl⟩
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
  refine ⟨rfl, ofNat_add _ _, rfl, ?_, ?_, ?_, rfl⟩
  · intro i
    dsimp only [EVM.State.replaceStackAndIncrPC, EVM.State.incrPC, MachineState.mstore, MachineState.writeWord,
      writeBytes, SharedState.calldatacopy, SharedState.codeCopy]
    rw [pv_write _ _ _ _ _ _ (by omega) (by omega) (by omega)]
    simp only [wmem, hM]
  · dsimp only [EVM.State.replaceStackAndIncrPC, EVM.State.incrPC, MachineState.mstore, MachineState.writeWord,
      writeBytes, SharedState.calldatacopy, SharedState.codeCopy]
    have := length_write v.toByteArray ms.memory 0 a.toNat 32 (by omega) (by omega) (by omega)
    omega
  · dsimp only [EVM.State.replaceStackAndIncrPC, EVM.State.incrPC, MachineState.mstore, MachineState.writeWord,
      writeBytes, SharedState.calldatacopy, SharedState.codeCopy]
    have hw := length_write v.toByteArray ms.memory 0 a.toNat 32 (by omega) (by omega) (by omega)
    exact M_bound _ _ _ _ _ haw (by omega) (by omega) hw

theorem op_calldatacopy {I s s' pc a b n stk M rd f c g} (hH : Holds I s pc (a :: b :: n :: stk) M rd)
    (ha : a.toNat + n.toNat < 2^16) (hn : 0 < n.toNat)
    (h : EVM.step (f+1) c (some (.CALLDATACOPY, none)) { s with gasAvailable := g } = .ok s') :
    Holds I s' (pc + 1) stk (wmem M (bl I.calldata) b.toNat a.toNat n.toNat) rd := by
  op_start
  refine ⟨rfl, ofNat_add _ _, rfl, ?_, ?_, ?_, rfl⟩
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
  · dsimp only [EVM.State.replaceStackAndIncrPC, EVM.State.incrPC, MachineState.mstore, MachineState.writeWord,
      writeBytes, SharedState.calldatacopy, SharedState.codeCopy]
    have hw := length_write ts.executionEnv.calldata ms.memory b.toNat a.toNat n.toNat (by omega) (by omega) (by omega)
    exact M_bound _ _ _ _ _ haw (by omega) (by omega) hw

theorem op_codecopy {I s s' pc a b n stk M rd f c g} (hH : Holds I s pc (a :: b :: n :: stk) M rd)
    (ha : a.toNat + n.toNat < 2^16) (hn : 0 < n.toNat)
    (h : EVM.step (f+1) c (some (.CODECOPY, none)) { s with gasAvailable := g } = .ok s') :
    Holds I s' (pc + 1) stk (wmem M (bl I.code) b.toNat a.toNat n.toNat) rd := by
  op_start
  refine ⟨rfl, ofNat_add _ _, rfl, ?_, ?_, ?_, rfl⟩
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
  · dsimp only [EVM.State.replaceStackAndIncrPC, EVM.State.incrPC, MachineState.mstore, MachineState.writeWord,
      writeBytes, SharedState.calldatacopy, SharedState.codeCopy]
    have hw := length_write ts.executionEnv.code ms.memory b.toNat a.toNat n.toNat (by omega) (by omega) (by omega)
    exact M_bound _ _ _ _ _ haw (by omega) (by omega) hw

theorem op_return {I s s' pc a n stk M rd f c g} (hH : Holds I s pc (a :: n :: stk) M rd)
    (hn : n.toNat < 2^32)
    (h : EVM.step (f+1) c (some (.RETURN, none)) { s with gasAvailable := g } = .ok s') :
    bl s'.H_return = ((List.range n.toNat).map fun k => M (a.toNat + k)) ∧ s'.returnData = rd := by
  op_start
  refine ⟨?_, rfl⟩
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

end QuillVerifierProof
