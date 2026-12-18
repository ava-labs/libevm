import QuillVerifierProof.Template
import QuillVerifierProof.Bytes
open EvmYul EVM QuillVerifierProof

namespace QuillVerifierProof

/-- `X`'s exceptional-halting check `Z`, without `do`-notation join points. -/
def Zc (vj : Array UInt256) (w : Operation .EVM) (s : EVM.State) :
    Except EVM.ExecutionException (EVM.State × ℕ) :=
  let cost₁ := memoryExpansionCost s w
  if s.gasAvailable.toNat < cost₁ then .error .OutOfGass else
  let s := { s with gasAvailable := s.gasAvailable - .ofNat cost₁ }
  let cost₂ := C' s w
  if s.gasAvailable.toNat < cost₂ then .error .OutOfGass else
  if δ w = none then .error .InvalidInstruction else
  if s.stack.length < (δ w).getD 0 then .error .StackUnderflow else
  if w = .JUMP ∧ X.notIn s.stack[0]? vj then .error .BadJumpDestination else
  if w = .JUMPI ∧ (s.stack[1]? ≠ some ⟨0⟩) ∧ X.notIn s.stack[0]? vj then .error .BadJumpDestination else
  if w = .RETURNDATACOPY ∧ (s.stack.getD 1 ⟨0⟩).toNat + (s.stack.getD 2 ⟨0⟩).toNat > s.returnData.size then
    .error .InvalidMemoryAccess else
  if s.stack.length - (δ w).getD 0 + (α w).getD 0 > 1024 then .error .StackOverflow else
  if (¬ s.executionEnv.perm) ∧
      decide (w ∈ [.CREATE, .CREATE2, .SSTORE, .SELFDESTRUCT, .LOG0, .LOG1, .LOG2, .LOG3, .LOG4, .TSTORE] ∨
        (w = .CALL ∧ s.stack[2]? ≠ some ⟨0⟩)) then .error .StaticModeViolation else
  if (w = .SSTORE) ∧ s.gasAvailable.toNat ≤ GasConstants.Gcallstipend then .error .OutOfGass else
  if w.isCreate ∧ s.stack.getD 2 ⟨0⟩ > ⟨49152⟩ then .error .OutOfGass else
  .ok (s, cost₂)

/-- One iteration of `X` after a successful `Zc`. -/
def Xc (f : ℕ) (vj : Array UInt256) (w : Operation .EVM) (arg : Option (UInt256 × ℕ))
    (s₁ : EVM.State) (c₂ : ℕ) : Except EVM.ExecutionException (ExecutionResult EVM.State) := do
  let s' ← EVM.step f c₂ (some (w, arg)) s₁
  match (if w ∈ [.RETURN, .REVERT] then some s'.H_return
      else if w ∈ [.STOP, .SELFDESTRUCT] then some .empty else none) with
  | none => X f vj s'
  | some o => if w == .REVERT then .ok (.revert s'.gasAvailable o) else .ok (.success s' o)

theorem X_succ (f : ℕ) (vj : Array UInt256) (s : EVM.State) :
    X (f+1) vj s =
      match (decode s.executionEnv.code s.pc).getD (.STOP, none) with
      | (w, arg) =>
        match Zc vj w s with
        | .error e => .error e
        | .ok (s₁, c₂) => Xc f vj w arg s₁ c₂ := by
  rw [X.eq_2]
  rfl

theorem ite_err {ε α : Type} {c : Prop} [Decidable c] {e : ε} {x : Except ε α} {y : α}
    (h : (if c then .error e else x) = .ok y) : x = .ok y := by
  by_cases hc : c
  · rw [if_pos hc] at h; cases h
  · rwa [if_neg hc] at h

theorem Zc_ok {vj w s s₁ c₂} (h : Zc vj w s = .ok (s₁, c₂)) :
    s₁ = { s with gasAvailable := s.gasAvailable - .ofNat (memoryExpansionCost s w) } := by
  unfold Zc at h
  dsimp only at h
  repeat (replace h := ite_err h)
  cases h; rfl

/-- One step of `X` for an instruction that neither halts nor is `X`'s last. -/
theorem X_run {f vj s r w arg} (hdec : decode s.executionEnv.code s.pc = some (w, arg))
    (hH1 : w ∉ [.RETURN, .REVERT]) (hH2 : w ∉ [.STOP, .SELFDESTRUCT])
    (h : X (f+1) vj s = .ok r) :
    ∃ f' c g s', f = f' + 1 ∧
      EVM.step (f'+1) c (some (w, arg)) { s with gasAvailable := g } = .ok s' ∧ X f vj s' = .ok r := by
  rw [X_succ, hdec] at h
  simp only [Option.getD_some] at h
  split at h
  · cases h
  rename_i s₁ c₂ hz
  have := Zc_ok hz; subst this
  unfold Xc at h
  cases f with
  | zero => simp [EVM.step, bind, Except.bind] at h
  | succ f' =>
    simp only [bind, Except.bind] at h
    split at h
    · cases h
    rename_i s' hs
    refine ⟨f', c₂, _, s', rfl, hs, ?_⟩
    simpa [hH1, hH2] using h

/-- The last step of `X`, for a halting instruction. -/
theorem X_halt {f vj s r w arg} (hdec : decode s.executionEnv.code s.pc = some (w, arg))
    (hw : w ∈ [.RETURN, .REVERT])
    (h : X (f+1) vj s = .ok r) :
    ∃ f' c g s', f = f' + 1 ∧
      EVM.step (f'+1) c (some (w, arg)) { s with gasAvailable := g } = .ok s' ∧
      r = if w == .REVERT then .revert s'.gasAvailable s'.H_return else .success s' s'.H_return := by
  rw [X_succ, hdec] at h
  simp only [Option.getD_some] at h
  split at h
  · cases h
  rename_i s₁ c₂ hz
  have := Zc_ok hz; subst this
  unfold Xc at h
  cases f with
  | zero => simp [EVM.step, bind, Except.bind] at h
  | succ f' =>
    simp only [bind, Except.bind] at h
    split at h
    · cases h
    rename_i s' hs
    refine ⟨f', c₂, _, s', rfl, hs, ?_⟩
    simp only [hw, if_true] at h
    split at h <;> (cases h; simp_all)

end QuillVerifierProof
