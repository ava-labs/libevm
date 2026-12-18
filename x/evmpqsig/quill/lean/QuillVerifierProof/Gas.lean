import QuillVerifierProof.Main

/-!
# Gas-checked execution

Lemmas for running `X` forwards with enough gas: one step of `X` (`fwd`, `fwd_fin`), and the
`STATICCALL` to the ML-DSA precompile (`fwd_call`), with the gas left afterwards.
-/

open EvmYul EVM QuillVerifierProof
namespace QuillVerifierProof

theorem toNat_sub_ofNat (a : UInt256) (c : ℕ) (h : c ≤ a.toNat) : (a - .ofNat c).toNat = a.toNat - c := by
  obtain ⟨⟨a, ha⟩⟩ := a
  simp only [UInt256.toNat] at h ⊢
  show ((⟨a, ha⟩ : Fin _) - (UInt256.ofNat c).val).val = _
  have hc : (UInt256.ofNat c).val.val = c := by
    simp only [UInt256.ofNat, Id.run, Fin.ofNat]; exact Nat.mod_eq_of_lt (by omega)
  rw [Fin.sub_def]; simp only [hc]
  rw [show UInt256.size - c + a = (a - c) + UInt256.size by omega, Nat.add_mod_right, Nat.mod_eq_of_lt (by omega)]

theorem Zc_eq {vj w s k} (hδ : δ w = some k) (hk : k ≤ s.stack.length)
    (hg1 : memoryExpansionCost s w ≤ s.gasAvailable.toNat)
    (hg2 : C' { s with gasAvailable := s.gasAvailable - .ofNat (memoryExpansionCost s w) } w
      ≤ s.gasAvailable.toNat - memoryExpansionCost s w)
    (hj : w ≠ .JUMP)
    (hji : w = .JUMPI → X.notIn s.stack[0]? vj = false)
    (hr : w ≠ .RETURNDATACOPY)
    (ho : s.stack.length - k + (α w).getD 0 ≤ 1024)
    (hW : w ∉ [.CREATE, .CREATE2, .SSTORE, .SELFDESTRUCT, .LOG0, .LOG1, .LOG2, .LOG3, .LOG4, .TSTORE, .CALL])
    (hc : w.isCreate = false) :
    Zc vj w s = .ok ({ s with gasAvailable := s.gasAvailable - .ofNat (memoryExpansionCost s w) },
      C' { s with gasAvailable := s.gasAvailable - .ofNat (memoryExpansionCost s w) } w) := by
  have hsub := toNat_sub_ofNat _ _ hg1
  unfold Zc
  simp only [hδ, Option.getD_some]
  rw [if_neg (by omega), if_neg (by simp only [hsub]; omega), if_neg (by simp), if_neg (by simp; omega)]
  rw [if_neg (by simp [hj]), if_neg (by intro ⟨h1, _, h3⟩; simp [hji h1] at h3), if_neg (by simp [hr]),
    if_neg (by simp; omega)]
  rw [if_neg (by simp at hW ⊢; tauto), if_neg (by intro ⟨h1, _⟩; simp [h1] at hW), if_neg (by simp [hc])]


theorem X_fwd {f vj s w arg s₁ c₂ s'} (hdec : decode s.executionEnv.code s.pc = some (w, arg))
    (hw1 : w ∉ [.RETURN, .REVERT]) (hw2 : w ∉ [.STOP, .SELFDESTRUCT])
    (hz : Zc vj w s = .ok (s₁, c₂)) (hs : EVM.step f c₂ (some (w, arg)) s₁ = .ok s') :
    X (f+1) vj s = X f vj s' := by
  rw [X_succ, hdec]
  simp only [Option.getD_some, hz]
  unfold Xc
  simp only [bind, Except.bind, hs]
  simp [hw1, hw2]

theorem X_fin {f vj s w arg s₁ c₂ s'} (hdec : decode s.executionEnv.code s.pc = some (w, arg))
    (hw : w ∈ [.RETURN, .REVERT])
    (hz : Zc vj w s = .ok (s₁, c₂)) (hs : EVM.step f c₂ (some (w, arg)) s₁ = .ok s') :
    X (f+1) vj s = .ok (if w == .REVERT then .revert s'.gasAvailable s'.H_return else .success s' s'.H_return) := by
  rw [X_succ, hdec]
  simp only [Option.getD_some, hz]
  unfold Xc
  simp only [bind, Except.bind, hs]
  simp only [hw, if_true]
  split <;> rfl

/-- One gas-checked step of `X` for an instruction that does not halt. -/
theorem fwd {I s pc stk M rd vj w arg k mc c K γ} {a' : ℕ} {P : EVM.State → Prop}
    (hH : Holds I s pc stk M rd) (hg : s.gasAvailable.toNat + K = γ)
    (hdec : decode I.code (.ofNat pc) = some (w, arg))
    (hw1 : w ∉ [.RETURN, .REVERT]) (hw2 : w ∉ [.STOP, .SELFDESTRUCT])
    (hδ : δ w = some k) (hk : k ≤ stk.length) (ho : stk.length - k + (α w).getD 0 ≤ 1024)
    (hj : w ≠ .JUMP) (hji : w = .JUMPI → X.notIn stk[0]? vj = false) (hr : w ≠ .RETURNDATACOPY)
    (hW : w ∉ [.CREATE, .CREATE2, .SSTORE, .SELFDESTRUCT, .LOG0, .LOG1, .LOG2, .LOG3, .LOG4, .TSTORE, .CALL])
    (hc : w.isCreate = false)
    (hmc : memoryExpansionCost s w = mc)
    (hC : C' { s with gasAvailable := s.gasAvailable - .ofNat mc } w = c)
    (hsuf : K + mc + c ≤ γ)
    (hstep : ∀ f g s', EVM.step (f+1) c (some (w, arg)) { s with gasAvailable := g } = .ok s' →
      P s' ∧ s'.gasAvailable = g - .ofNat c ∧ s'.activeWords.toNat = a')
    (hex : ∀ g, ∃ s', ∀ f, EVM.step (f+1) c (some (w, arg)) { s with gasAvailable := g } = .ok s') :
    ∃ s', (∀ f, X (f+2) vj s = X (f+1) vj s') ∧ P s' ∧
      s'.gasAvailable.toNat + (K + mc + c) = γ ∧ s'.activeWords.toNat = a' := by
  have hst := hH.stack
  have hz := Zc_eq (vj := vj) hδ (by rw [hst]; exact hk) (by omega) (by rw [hmc, hC]; omega) hj
    (by rw [hst]; exact hji) hr (by rw [hst]; exact ho) hW hc
  rw [hmc, hC] at hz
  obtain ⟨s', hs⟩ := hex (s.gasAvailable - .ofNat mc)
  obtain ⟨hP, hg', ha'⟩ := hstep _ _ _ (hs 0)
  refine ⟨s', fun f => ?_, hP, ?_, ha'⟩
  · exact X_fwd (by rw [hH.env, hH.pc]; exact hdec) hw1 hw2 hz (hs f)
  · rw [hg', toNat_sub_ofNat _ _ (by rw [toNat_sub_ofNat _ _ (by omega)]; omega), toNat_sub_ofNat _ _ (by omega)]
    omega

/-- The last, gas-checked, step of `X`, for an instruction that halts. -/
theorem fwd_fin {I s pc stk M rd vj w arg k mc c K γ} {P : EVM.State → Prop}
    (hH : Holds I s pc stk M rd) (hg : s.gasAvailable.toNat + K = γ)
    (hdec : decode I.code (.ofNat pc) = some (w, arg)) (hw : w ∈ [.RETURN, .REVERT])
    (hδ : δ w = some k) (hk : k ≤ stk.length) (ho : stk.length - k + (α w).getD 0 ≤ 1024)
    (hj : w ≠ .JUMP) (hji : w = .JUMPI → X.notIn stk[0]? vj = false) (hr : w ≠ .RETURNDATACOPY)
    (hW : w ∉ [.CREATE, .CREATE2, .SSTORE, .SELFDESTRUCT, .LOG0, .LOG1, .LOG2, .LOG3, .LOG4, .TSTORE, .CALL])
    (hc : w.isCreate = false)
    (hmc : memoryExpansionCost s w = mc)
    (hC : C' { s with gasAvailable := s.gasAvailable - .ofNat mc } w = c)
    (hsuf : K + mc + c ≤ γ)
    (hstep : ∀ f g s', EVM.step (f+1) c (some (w, arg)) { s with gasAvailable := g } = .ok s' → P s')
    (hex : ∀ g, ∃ s', ∀ f, EVM.step (f+1) c (some (w, arg)) { s with gasAvailable := g } = .ok s') :
    ∃ s', (∀ f, X (f+2) vj s =
      .ok (if w == .REVERT then .revert s'.gasAvailable s'.H_return else .success s' s'.H_return)) ∧ P s' := by
  have hst := hH.stack
  have hz := Zc_eq (vj := vj) hδ (by rw [hst]; exact hk) (by omega) (by rw [hmc, hC]; omega) hj
    (by rw [hst]; exact hji) hr (by rw [hst]; exact ho) hW hc
  rw [hmc, hC] at hz
  obtain ⟨s', hs⟩ := hex (s.gasAvailable - .ofNat mc)
  exact ⟨s', fun f => X_fin (by rw [hH.env, hH.pc]; exact hdec) hw hz (hs f), hstep _ _ _ (hs 0)⟩

/-- `Cₘ` of `n` words. -/
def cm (n : ℕ) : ℕ := 3 * n + n * n / 512

theorem M_pos {a f l : ℕ} (h : 0 < l) : MachineState.M a f l = max a ((f + l + 31) / 32) := by
  unfold MachineState.M; split <;> omega

theorem mec (s : EVM.State) (w : Operation .EVM) :
    memoryExpansionCost s w = cm (memoryExpansionCost.μᵢ' s w).toNat - cm s.activeWords.toNat := rfl

/-- Memory words the Quill Verifier uses. -/
def qw (sl pl : ℕ) : ℕ := (pl + sl + 64 + 31) / 32

theorem Θ_fuel (f : ℕ) blobs cA gbh blocks σ σ₀ A s o r p' g p v v' d e H w :
    Θ (f+1) blobs cA gbh blocks σ σ₀ A s o r (.Precompiled p') g p v v' d e H w =
      Θ 1 blobs cA gbh blocks σ σ₀ A s o r (.Precompiled p') g p v v' d e H w := by
  rw [Θ.eq_2, Θ.eq_2]

theorem Θ_mldsa0 blobs cA gbh blocks σ σ₀ A s o r g p v v' d e H w :
    ∃ cA' σ' A',
      Θ 1 blobs cA gbh blocks σ σ₀ A s o r (.Precompiled mldsaPrecompile) g p v v' d e H w
        = .ok (cA', σ', (if mldsaGas d ≤ g.toNat then g - .ofNat (mldsaGas d) else ⟨0⟩), A',
          decide (mldsaGas d ≤ g.toNat), (if mldsaGas d ≤ g.toNat then mldsaOut d else .empty)) := by
  rw [Θ.eq_2]
  simp only [runPrecompiled, bind, Except.bind]
  simp only [if_true, Ξ_MLDSA]
  by_cases hg : mldsaGas d ≤ g.toNat
  · rw [if_neg (show ¬ g.toNat < mldsaGas d by omega)]; simp [hg, mldsaOut]
  · rw [if_pos (show g.toNat < mldsaGas d by omega)]; simp [hg]

theorem Θ_mldsa' blobs cA gbh blocks σ σ₀ A s o r g p v v' d e H w :
    ∃ cA' σ' A', ∀ f,
      Θ (f+1) blobs cA gbh blocks σ σ₀ A s o r (.Precompiled mldsaPrecompile) g p v v' d e H w
        = .ok (cA', σ', (if mldsaGas d ≤ g.toNat then g - .ofNat (mldsaGas d) else ⟨0⟩), A',
          decide (mldsaGas d ≤ g.toNat), (if mldsaGas d ≤ g.toNat then mldsaOut d else .empty)) := by
  obtain ⟨cA', σ', A', h⟩ := Θ_mldsa0 blobs cA gbh blocks σ σ₀ A s o r g p v v' d e H w
  exact ⟨cA', σ', A', fun f => (Θ_fuel ..).trans h⟩

theorem call_mldsa_fwd {c blobs gas src rcp t v' io is oo os perm st}
    (ht : AccountAddress.ofUInt256 t = mldsaPrecompile) (hd : st.executionEnv.depth < 1024)
    (hg : mldsaGas (st.memory.readWithPadding io.toNat is.toNat) ≤
      (UInt256.ofNat (Ccallgas (AccountAddress.ofUInt256 t) (AccountAddress.ofUInt256 rcp) ⟨0⟩ gas
          st.accountMap st.toMachineState st.substate)).toNat) :
    ∃ st', (∀ f, call (f+2) c blobs gas src rcp t ⟨0⟩ v' io is oo os perm st = .ok (⟨1⟩, st')) ∧
      st'.gasAvailable = st.gasAvailable - .ofNat c +
        (.ofNat (Ccallgas (AccountAddress.ofUInt256 t) (AccountAddress.ofUInt256 rcp) ⟨0⟩ gas
          st.accountMap st.toMachineState st.substate) -
          .ofNat (mldsaGas (st.memory.readWithPadding io.toNat is.toNat))) := by
  obtain ⟨cA', σ', A', hΘ⟩ := Θ_mldsa' _ _ _ _ _ _ _ _ _ _ _ _ _ _
    (st.memory.readWithPadding io.toNat is.toNat) _ _ _
  rw [ht] at hg
  have hf : ¬ (⟨0⟩ : UInt256) > Option.elim (st.accountMap.find? st.executionEnv.codeOwner) ⟨0⟩
      (·.balance) := fun h => Nat.not_lt_zero _ h
  have hd' : (st.executionEnv.depth == 1024) = false := by simp; omega
  refine' ⟨_, fun f => _, _⟩
  rotate_left
  rw [call.eq_2]
  simp only [ht, toExecute_mldsa, bind, Except.bind]
  have h0 : (⟨0⟩ : UInt256) ≤ Option.option ⟨0⟩ (fun x => x.balance)
      (Batteries.RBMap.find? st.accountMap st.executionEnv.codeOwner) := Nat.zero_le _
  rw [if_pos ⟨h0, hd⟩]
  rw [hΘ]
  simp only [if_pos hg, decide_eq_true hg, hf, hd', decide_false, Bool.or_false]
  exact rfl
  rw [ht]; rfl


theorem toNat_add_lt (a b : UInt256) (h : a.toNat + b.toNat < 2^256) : (a + b).toNat = a.toNat + b.toNat := by
  obtain ⟨⟨a, ha⟩⟩ := a; obtain ⟨⟨b, hb⟩⟩ := b
  show ((⟨a, ha⟩ : Fin _) + ⟨b, hb⟩).val = _
  rw [Fin.add_def]; exact Nat.mod_eq_of_lt (by simp [UInt256.toNat] at h; simp [UInt256.size]; omega)

theorem Caccess_le (a : AccountAddress) (A : Substate) : Caccess a A ≤ 2600 := by
  unfold Caccess; split <;> simp [GasConstants.Gwarmaccess, GasConstants.Gcoldaccountaccess]

theorem Cextra_zero (t r : AccountAddress) σ A : Cextra t r ⟨0⟩ σ A = Caccess t A := by
  have h : (({ val := 0 } : UInt256) != { val := 0 }) = false := by decide
  simp [Cextra, Cxfer, Cnew, h]

theorem Ccallgas_eq (t r : AccountAddress) (g : UInt256) σ (μ : MachineState) A
    (h : Caccess t A ≤ μ.gasAvailable.toNat) (hg : L (μ.gasAvailable.toNat - Caccess t A) ≤ g.toNat) :
    Ccallgas t r ⟨0⟩ g σ μ A = L (μ.gasAvailable.toNat - Caccess t A) := by
  show Cgascap t r ⟨0⟩ g σ μ A = _
  unfold Cgascap; rw [Cextra_zero, if_pos h]; exact Nat.min_eq_left hg

theorem C'_static (s : EVM.State) : C' s .STATICCALL =
    Ccallgas (AccountAddress.ofUInt256 s.stack[1]!) (AccountAddress.ofUInt256 s.stack[1]!) ⟨0⟩ s.stack[0]!
      s.accountMap s.toMachineState s.substate + Caccess (AccountAddress.ofUInt256 s.stack[1]!) s.substate := by
  show Cgascap _ _ _ _ _ _ _ + Cextra _ _ _ _ _ = _
  rw [Cextra_zero]; rfl

theorem toNat_lt (a : UInt256) : a.toNat < 2^256 := a.val.isLt

theorem toNat_ofNat_lt {n : ℕ} (h : n < 2^256) : (UInt256.ofNat n).toNat = n := by
  simp only [UInt256.toNat, UInt256.ofNat, Id.run, Fin.ofNat]; exact Nat.mod_eq_of_lt h

set_option maxHeartbeats 1000000 in
theorem fwd_call {I s pc dst is stk M rd vj K γ d}
    (hH : Holds I s pc (s.gasAvailable :: dst :: ⟨0⟩ :: is :: ⟨0⟩ :: .ofNat 32 :: stk) M rd)
    (hg : s.gasAvailable.toNat + K = γ)
    (hdec : decode I.code (.ofNat pc) = some (.STATICCALL, none))
    (ht : AccountAddress.ofUInt256 dst = mldsaPrecompile)
    (his : is.toNat < 2^16) (his0 : 0 < is.toNat) (hstk : stk.length ≤ 1000)
    (hmc : memoryExpansionCost s .STATICCALL = 0) (hd : I.depth < 1024)
    (hdd : (⟨⟨(List.range is.toNat).map M⟩⟩ : ByteArray) = d)
    (hsuf : K + 2600 + mldsaGas d + mldsaGas d / 63 + 1 ≤ γ) :
    ∃ s', (∀ f, X (f+4) vj s = X (f+3) vj s') ∧
      (∃ M', Holds I s' (pc + 1) (⟨1⟩ :: stk) M' (mldsaOut d) ∧
        ∀ i, M' i = wmem M (bl (mldsaOut d)) 0 0 (bl (mldsaOut d)).length i) ∧
      (∃ ca, ca ≤ 2600 ∧ s'.gasAvailable.toNat + (K + ca + mldsaGas d) = γ) ∧
      s'.activeWords = .ofNat (MachineState.M (MachineState.M s.activeWords.toNat 0 is.toNat) 0 32) := by
  generalize hm : mldsaGas d = m at *
  have hst := hH.stack
  have hrd : s.memory.readWithPadding (UInt256.toNat ⟨0⟩) is.toNat = d := by
    rw [← hdd]; apply ba_ext; rw [bl_readWithPadding _ _ _ (by omega)]
    simp [slice, hH.mem, bl_mk, toNat_zero]
  obtain ⟨ca, hca⟩ : ∃ ca, Caccess (AccountAddress.ofUInt256 dst) s.substate = ca := ⟨_, rfl⟩
  have hca' : ca ≤ 2600 := hca ▸ Caccess_le _ _
  have hav0 : (s.gasAvailable - .ofNat 0).toNat = s.gasAvailable.toNat := by
    rw [toNat_sub_ofNat _ _ (by omega)]; rfl
  have hL : L (s.gasAvailable.toNat - ca) ≤ s.gasAvailable.toNat - ca := by unfold L; omega
  have hLm : m ≤ L (s.gasAvailable.toNat - ca) := by unfold L; omega
  have hcg : Ccallgas (AccountAddress.ofUInt256 dst) (AccountAddress.ofUInt256 dst) ⟨0⟩ s.gasAvailable
      s.accountMap { s.toMachineState with gasAvailable := s.gasAvailable - .ofNat 0 } s.substate =
      L (s.gasAvailable.toNat - ca) := by
    rw [Ccallgas_eq _ _ _ _ { s.toMachineState with gasAvailable := s.gasAvailable - .ofNat 0 } _
      (by show _ ≤ (s.gasAvailable - .ofNat 0).toNat; rw [hav0, hca]; omega)
      (by show L ((s.gasAvailable - .ofNat 0).toNat - _) ≤ _; rw [hav0, hca]; omega)]
    show L ((s.gasAvailable - .ofNat 0).toNat - _) = _; rw [hav0, hca]
  have hC : C' { s with gasAvailable := s.gasAvailable - .ofNat 0 } .STATICCALL =
      L (s.gasAvailable.toNat - ca) + ca := by
    rw [C'_static]; simp only [hst, List.getElem!_cons_zero, List.getElem!_cons_succ]
    rw [← hcg, ← hca]
  have hz := Zc_eq (vj := vj) (w := .STATICCALL) (s := s) (k := 6) rfl (by simp [hst])
    (by rw [hmc]; omega) (by rw [hmc, hC, Nat.sub_zero]; omega) (by decide) (fun h => by cases h) (by decide)
    (by simp [hst]; show stk.length + 1 ≤ 1024; omega) (by decide) rfl
  rw [hmc, hC] at hz
  have hd' : ({ { s with gasAvailable := s.gasAvailable - UInt256.ofNat 0 } with
      execLength := s.execLength + 1 } : EVM.State).executionEnv.depth < 1024 := by
    rw [← hH.env] at hd; exact hd
  have key := call_mldsa_fwd (c := L (s.gasAvailable.toNat - ca) + ca)
    (blobs := s.executionEnv.blobVersionedHashes) (gas := s.gasAvailable) (src := .ofNat s.executionEnv.codeOwner)
    (rcp := dst) (t := dst) (v' := ⟨0⟩) (io := ⟨0⟩) (is := is) (oo := ⟨0⟩) (os := .ofNat 32) (perm := false)
    (st := { { s with gasAvailable := s.gasAvailable - UInt256.ofNat 0 } with execLength := s.execLength + 1 })
    ht hd' (by
      dsimp only
      rw [hrd, hm]
      have hcg' := hcg; dsimp only at hcg'
      rw [hcg', toNat_ofNat_lt (by have := toNat_lt s.gasAvailable; omega)]
      exact hLm)
  obtain ⟨st', hcall, hgas⟩ := key
  have hs : ∀ f, EVM.step (f+3) (L (s.gasAvailable.toNat - ca) + ca) (some (.STATICCALL, none))
      { s with gasAvailable := s.gasAvailable - .ofNat 0 } = .ok (st'.replaceStackAndIncrPC (⟨1⟩ :: stk)) := by
    intro f
    have h1 := hcall f
    dsimp only at h1
    revert h1
    obtain ⟨⟨ts, ms⟩, pc', stack', el⟩ := s
    simp only at hst
    subst hst
    intro h1
    simp only [EVM.step, bind, Except.bind, pure, Except.pure]
    dsimp only [Stack.pop6, liftM, monadLift]
    split
    · rename_i hv; cases hv
    · rename_i v hv
      cases hv
      dsimp only
      rw [h1]; rfl
  obtain ⟨x, o, M', hH', hx, ho, hM'⟩ := op_staticcall hH ht rfl rfl rfl his his0 (hs 0)
  have hx1 : x = ⟨1⟩ := by
    have := hH'.stack
    simp only [EVM.State.replaceStackAndIncrPC, EVM.State.incrPC] at this
    exact (List.cons.inj this).1.symm
  subst hx1
  rw [if_neg (by decide), hdd] at ho
  subst ho
  have hcg' := hcg; dsimp only at hcg'
  have hLt : L (s.gasAvailable.toNat - ca) < 2^256 := by have := toNat_lt s.gasAvailable; omega
  refine ⟨st'.replaceStackAndIncrPC (⟨1⟩ :: stk),
    fun f => X_fwd (by rw [hH.env, hH.pc]; exact hdec) (by decide) (by decide) hz (hs f),
    ⟨M', hH', hM'⟩, ⟨ca, hca', ?_⟩, ?_⟩
  · show st'.gasAvailable.toNat + _ = _
    dsimp only at hgas
    rw [hrd, hm, hcg'] at hgas
    rw [hgas, toNat_add_lt _ _ ?_] <;>
      rw [toNat_sub_ofNat _ _ (by rw [hav0]; omega), hav0, toNat_sub_ofNat _ _ (by rw [toNat_ofNat_lt hLt]; omega),
        toNat_ofNat_lt hLt]
    · omega
    · have := toNat_lt s.gasAvailable; omega
  · obtain ⟨-, -, -, -, -, -, haw, -⟩ := call_mldsa ht (hcall 0)
    show st'.activeWords = _
    rw [haw]; rfl

end QuillVerifierProof
