import QuillVerifierProof.Ops

namespace QuillVerifierProof
open EvmYul EVM

theorem toExecute_mldsa (σ : AccountMap .EVM) : toExecute .EVM σ mldsaPrecompile = .Precompiled mldsaPrecompile := by
  unfold toExecute; rw [if_pos (by decide)]

/-- The precompile's output when it succeeds. -/
def mldsaOut (d : ByteArray) : ByteArray := if mldsaVerify d then (UInt256.ofNat 1).toByteArray else .empty

theorem Θ_mldsa (f : ℕ) blobs cA gbh blocks σ σ₀ A s o r g p v v' d e H w :
    ∃ cA' σ' g' A' z out,
      Θ (f+1) blobs cA gbh blocks σ σ₀ A s o r (.Precompiled mldsaPrecompile) g p v v' d e H w
        = .ok (cA', σ', g', A', z, out) ∧ out = (if z then mldsaOut d else .empty) ∧
      (z = true ↔ mldsaGas d ≤ g.toNat) := by
  rw [Θ.eq_2]
  simp only [runPrecompiled, if_pos rfl, bind, Except.bind, pure]
  refine ⟨_, _, _, _, _, _, rfl, ?_⟩
  simp only [Ξ_MLDSA]
  split <;> rename_i hg <;> simp [mldsaOut] <;> omega

theorem call_mldsa {f c blobs gas src rcp t v' io is oo os perm st x st'}
    (ht : AccountAddress.ofUInt256 t = mldsaPrecompile)
    (h : call (f+1) c blobs gas src rcp t ⟨0⟩ v' io is oo os perm st = .ok (x, st')) :
    ∃ o, st'.executionEnv = st.executionEnv ∧
      st'.pc = st.pc ∧ st'.stack = st.stack ∧ st'.returnData = o ∧
      st'.memory = o.write 0 st.memory oo.toNat (min os (.ofNat o.size)).toNat ∧
      st'.activeWords = .ofNat (MachineState.M (MachineState.M st.activeWords.toNat io.toNat is.toNat)
        oo.toNat os.toNat) ∧
      (x = ⟨0⟩ ∨ x = ⟨1⟩) ∧
      o = (if x = ⟨0⟩ then .empty else mldsaOut (st.memory.readWithPadding io.toNat is.toNat)) ∧
      (x = ⟨0⟩ → 1024 ≤ st.executionEnv.depth ∨
        (UInt256.ofNat (Ccallgas (AccountAddress.ofUInt256 t) (AccountAddress.ofUInt256 rcp) ⟨0⟩ gas
          st.accountMap st.toMachineState st.substate)).toNat <
          mldsaGas (st.memory.readWithPadding io.toNat is.toNat)) := by
  rw [call.eq_2] at h
  simp only [ht, toExecute_mldsa, bind, Except.bind] at h
  split at h
  · rename_i hcond
    cases f with
    | zero => simp [Θ] at h
    | succ f =>
      obtain ⟨cA', σ', g', A', z, out, hΘ, hout, hz⟩ := Θ_mldsa f _ _ _ _ _ _ _ _ _ _ _ _ _ _ _ _ _ _
      rw [hΘ] at h
      simp only [pure, Except.pure] at h
      cases h
      rw [ht]
      have hd : ¬ (st.executionEnv.depth == 1024) = true := by simp; omega
      have hf : ¬ (⟨0⟩ : UInt256) > Option.elim (st.accountMap.find? st.executionEnv.codeOwner) ⟨0⟩
          (·.balance) := fun h => Nat.not_lt_zero _ h
      refine ⟨out, rfl, rfl, rfl, rfl, rfl, rfl, ?_⟩
      cases z <;> simp_all
  · rename_i hcond
    cases h
    rw [ht]
    have h0 : (⟨0⟩ : UInt256) ≤ Option.option ⟨0⟩ (fun x => x.balance)
        (Batteries.RBMap.find? st.accountMap st.executionEnv.codeOwner) := Nat.zero_le _
    refine ⟨.empty, rfl, rfl, rfl, rfl, rfl, rfl, ?_⟩
    refine ⟨Or.inl rfl, by simp, fun _ => Or.inl ?_⟩
    by_contra hlt
    exact hcond ⟨h0, by omega⟩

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
    (hos : os = .ofNat 32) (his : is.toNat < 2^16) (his0 : 0 < is.toNat)
    (h : EVM.step (f+1) c (some (.STATICCALL, none)) { s with gasAvailable := g } = .ok s') :
    ∃ x o M', Holds I s' (pc + 1) (x :: stk) M' o ∧ (x = ⟨0⟩ ∨ x = ⟨1⟩) ∧
      o = (if x = ⟨0⟩ then .empty else mldsaOut ⟨⟨(List.range is.toNat).map M⟩⟩) ∧
      ∀ i, M' i = wmem M (bl o) 0 0 (bl o).length i := by
  obtain ⟨hI, hpc, hstk, hM, hlen, haw, hrd⟩ := hH
  obtain ⟨⟨ts, ms⟩, pc', stack', el⟩ := s
  simp only at hI hpc hstk hM hlen haw hrd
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
  obtain ⟨o, hI', hpc', hstk', hrd', hmem', haw', hx01, ho, -⟩ := call_mldsa ht hr
  dsimp only at hmem' haw' ho
  have hd : ms.memory.readWithPadding io.toNat is.toNat = ⟨⟨(List.range is.toNat).map M⟩⟩ := by
    apply ba_ext; rw [bl_readWithPadding _ _ _ (by omega), hio]
    simp [slice, hM, bl_mk]
  rw [hd] at ho
  have hol : (bl o).length ≤ 32 := by
    rw [ho]; split
    · simp [bl_empty]
    · exact mldsaOut_len _
  have hn' : (min os (UInt256.ofNat o.size)).toNat = (bl o).length := by
    rw [toNat_min, hos, size_eq, toNat_ofNat_small (by omega), toNat_ofNat_small (by omega)]
    omega
  have hwl := length_write o ms.memory 0 oo.toNat (min os (UInt256.ofNat o.size)).toNat
    (by omega) (by omega) (by omega)
  rw [hn'] at hwl
  refine ⟨x, o, fun i => pv (bl st'.memory) i, ⟨?_, ?_, ?_, fun _ => rfl, ?_, ?_, ?_⟩, hx01, ho, fun i => ?_⟩
  · simpa [EVM.State.replaceStackAndIncrPC, EVM.State.incrPC] using hI'
  · simp only [EVM.State.replaceStackAndIncrPC, EVM.State.incrPC, hpc']; exact ofNat_add _ _
  · simp [EVM.State.replaceStackAndIncrPC, EVM.State.incrPC, Stack.push]
  · simp only [EVM.State.replaceStackAndIncrPC, EVM.State.incrPC]
    rw [hmem', hn']; omega
  · simp only [EVM.State.replaceStackAndIncrPC, EVM.State.incrPC]
    rw [hmem', haw', hn']
    have hM2 : ∀ w f l, 0 < l → MachineState.M w f l = max w ((f + l + 31) / 32) := by
      intro w f l hl; unfold MachineState.M; split <;> omega
    have hos' : os.toNat = 32 := by rw [hos]; rfl
    rw [hoo] at hwl
    rw [hM2 _ _ _ his0, hM2 _ _ _ (by omega), hos', hio, hoo]
    rw [toNat_ofNat_small (by simp only [Nat.max_def]; split <;> split <;> omega)]
    simp only [Nat.max_def]; split <;> split <;> omega
  · simpa [EVM.State.replaceStackAndIncrPC, EVM.State.incrPC] using hrd'
  · show pv (bl st'.memory) i = _
    rw [hmem', pv_write _ _ _ _ _ _ (by omega) (by omega) (by omega), hn', hoo]
    simp only [wmem, hM]

end QuillVerifierProof
