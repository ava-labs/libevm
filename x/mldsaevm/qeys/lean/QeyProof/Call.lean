import QeyProof.Ops

namespace QeyProof
open EvmYul EVM

theorem toExecute_mldsa (σ : AccountMap .EVM) : toExecute .EVM σ mldsaPrecompile = .Precompiled mldsaPrecompile := by
  unfold toExecute; rw [if_pos (by decide)]

/-- The precompile's output when it succeeds. -/
def mldsaOut (d : ByteArray) : ByteArray := if mldsaVerify d then (UInt256.ofNat 1).toByteArray else .empty

theorem Θ_mldsa (f : ℕ) blobs cA gbh blocks σ σ₀ A s o r g p v v' d e H w :
    ∃ cA' σ' g' A' z out,
      Θ (f+1) blobs cA gbh blocks σ σ₀ A s o r (.Precompiled mldsaPrecompile) g p v v' d e H w
        = .ok (cA', σ', g', A', z, out) ∧ (z = true → out = mldsaOut d) := by
  rw [Θ.eq_2]
  simp only [runPrecompiled, if_pos rfl, bind, Except.bind, pure]
  refine ⟨_, _, _, _, _, _, rfl, ?_⟩
  simp only [Ξ_MLDSA]
  split <;> simp [mldsaOut]

theorem call_mldsa {f c blobs gas src rcp t v' io is oo os perm st x st'}
    (ht : AccountAddress.ofUInt256 t = mldsaPrecompile)
    (h : call (f+1) c blobs gas src rcp t ⟨0⟩ v' io is oo os perm st = .ok (x, st')) :
    ∃ o, st'.executionEnv = st.executionEnv ∧
      st'.pc = st.pc ∧ st'.stack = st.stack ∧ st'.returnData = o ∧
      st'.memory = o.write 0 st.memory oo.toNat (min os (.ofNat o.size)).toNat ∧
      (x ≠ ⟨0⟩ → o = mldsaOut (st.memory.readWithPadding io.toNat is.toNat)) := by
  rw [call.eq_2] at h
  simp only [ht, toExecute_mldsa, bind, Except.bind] at h
  split at h
  · cases f with
    | zero => simp [Θ] at h
    | succ f =>
      obtain ⟨cA', σ', g', A', z, out, hΘ, hz⟩ := Θ_mldsa f _ _ _ _ _ _ _ _ _ _ _ _ _ _ _ _ _ _
      rw [hΘ] at h
      simp only [pure, Except.pure] at h
      cases h
      refine ⟨out, rfl, rfl, rfl, rfl, rfl, ?_⟩
      intro hx
      apply hz
      by_contra hz'
      simp [hz'] at hx
  · cases h
    refine ⟨.empty, rfl, rfl, rfl, rfl, rfl, ?_⟩
    simp

theorem toNat_min (a b : UInt256) : (min a b).toNat = min a.toNat b.toNat := by
  show (if a ≤ b then a else b).toNat = _
  have : a ≤ b ↔ a.toNat ≤ b.toNat := Iff.rfl
  by_cases h : a ≤ b
  · rw [if_pos h]; have := this.mp h; omega
  · rw [if_neg h]; rw [this] at h; omega

theorem mldsaOut_len (d : ByteArray) : (bl (mldsaOut d)).length ≤ 32 := by
  unfold mldsaOut; split
  · exact (length_toByteArray _).le
  · simp [bl_empty]

theorem op_staticcall {I s s' pc gas dst io is oo os stk M rd f c g}
    (hH : Holds I s pc (gas :: dst :: io :: is :: oo :: os :: stk) M rd)
    (ht : AccountAddress.ofUInt256 dst = mldsaPrecompile) (hio : io.toNat = 0) (hoo : oo.toNat = 0)
    (hos : os = .ofNat 32) (his : is.toNat < 2^16)
    (h : EVM.step (f+1) c (some (.STATICCALL, none)) { s with gasAvailable := g } = .ok s') :
    ∃ x o M', Holds I s' (pc + 1) (x :: stk) M' o ∧
      (x ≠ ⟨0⟩ → o = mldsaOut ⟨⟨(List.range is.toNat).map M⟩⟩ ∧
        ∀ i, M' i = wmem M (bl o) 0 0 (bl o).length i) := by
  obtain ⟨hI, hpc, hstk, hM, hlen, hrd⟩ := hH
  obtain ⟨⟨ts, ms⟩, pc', stack', el⟩ := s
  simp only at hI hpc hstk hM hlen hrd
  subst hI hpc hstk hrd
  cases f with
  | zero => cases h
  | succ f =>
  simp only [EVM.step, pure_bind] at h
  simp only [bind, Except.bind] at h
  split at h
  · cases h
  rename_i r hr
  have : r = (stk, gas, dst, io, is, oo, os) := by cases hr; rfl
  subst this
  split at h
  · cases h
  rename_i r hr
  obtain ⟨x, st'⟩ := r
  cases h
  obtain ⟨o, hI', hpc', hstk', hrd', hmem', hx⟩ := call_mldsa ht hr
  dsimp only at hmem' hx
  have hn : (min os (UInt256.ofNat o.size)).toNat ≤ 32 := by
    rw [toNat_min, hos]; exact Nat.min_le_left _ _
  refine ⟨x, o, fun i => pv (bl st'.memory) i, ⟨?_, ?_, ?_, fun _ => rfl, ?_, ?_⟩, ?_⟩
  · simpa [EVM.State.replaceStackAndIncrPC, EVM.State.incrPC] using hI'
  · simp only [EVM.State.replaceStackAndIncrPC, EVM.State.incrPC, hpc']; exact ofNat_add _ _
  · simp [EVM.State.replaceStackAndIncrPC, EVM.State.incrPC, Stack.push]
  · simp only [EVM.State.replaceStackAndIncrPC, EVM.State.incrPC]
    rw [hmem']
    have := length_write o ms.memory 0 oo.toNat (min os (UInt256.ofNat o.size)).toNat (by omega) (by omega) (by omega)
    omega
  · simpa [EVM.State.replaceStackAndIncrPC, EVM.State.incrPC] using hrd'
  · intro hx0
    have ho := hx hx0
    have hd : ms.memory.readWithPadding io.toNat is.toNat = ⟨⟨(List.range is.toNat).map M⟩⟩ := by
      apply ba_ext; rw [bl_readWithPadding _ _ _ (by omega), hio]
      simp [slice, hM, bl_mk]
    rw [hd] at ho
    refine ⟨ho, fun i => ?_⟩
    show pv (bl st'.memory) i = _
    have hol : (bl o).length ≤ 32 := ho ▸ mldsaOut_len _
    have hn' : (min os (UInt256.ofNat o.size)).toNat = (bl o).length := by
      rw [toNat_min, hos, size_eq, toNat_ofNat_small (by omega), toNat_ofNat_small (by omega)]
      omega
    rw [hmem', pv_write _ _ _ _ _ _ (by omega) (by omega) (by omega), hn', hoo]
    simp only [wmem, hM]

end QeyProof
