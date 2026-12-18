import QuillVerifierProof.Gas

/-!
# Liveness

`quillVerifier_fwd` runs the Quill Verifier forwards, with enough gas, to its `REVERT` or `RETURN`. `quillVerifier_spec` combines it
with `quillVerifier` to give the Quill Verifier's complete behaviour.
-/

open EvmYul EVM QuillVerifierProof
namespace QuillVerifierProof

set_option hygiene false in
macro "eff" : tactic => `(tactic| (
  have hst := hH.stack
  have ha0 := ha
  obtain ⟨⟨ts, ms⟩, pc', stack', el⟩ := s
  simp only at hst ha0
  subst hst
  cases hs
  first
    | exact ⟨rfl, ha0⟩
    | (refine ⟨rfl, ?_⟩
       simp (disch := omega) only [EVM.State.replaceStackAndIncrPC, EVM.State.incrPC, MachineState.mstore,
         MachineState.writeWord, MachineState.mload, writeBytes, SharedState.calldatacopy, SharedState.codeCopy, M_pos, ha0, toNat_ofNat_small, toNat_zero, qw]
       omega)))

set_option hygiene false in
macro "ex" : tactic => `(tactic| (
  intro g
  have hst := hH.stack
  obtain ⟨⟨ts, ms⟩, pc', stack', el⟩ := s
  simp only at hst
  subst hst
  exact ⟨_, fun _ => rfl⟩))

set_option hygiene false in
macro "fw" d:term "," L:term "," mc:term "," c:term : tactic => `(tactic| (
  obtain ⟨s', hX, hH', hg', ha'⟩ := fwd (vj := vj) (mc := $mc) (c := $c) (hH := hH) (hg := hg) (hdec := $d)
    (hw1 := by decide) (hw2 := by decide) (hδ := rfl) (hk := by simp) (ho := by simp <;> decide) (hj := by decide)
    (hji := fun h => by cases h) (hr := by decide) (hW := by decide) (hc := rfl)
    (hmc := by rw [mec]; exact Nat.sub_self _) (hC := rfl) (hsuf := by omega)
    (hstep := fun _ g s' hs => ⟨$L hH hs, by eff⟩) (hex := by ex)
  rw [hX]; clear hX hH hg ha s; rename' s' => s, hH' => hH, hg' => hg, ha' => ha))

instance : LawfulBEq UInt256 where
  eq_of_beq h := by rw [u256_beq] at h; simpa using h
  rfl := by intro a; rw [u256_beq]; simp

theorem op_gas' {I s s' pc stk M rd f c g} (hH : Holds I s pc stk M rd)
    (h : EVM.step (f+1) c (some (.GAS, none)) { s with gasAvailable := g } = .ok s') :
    Holds I s' (pc + 1) (s'.gasAvailable :: stk) M rd := by
  op_start
  exact ⟨rfl, ofNat_add _ _, rfl, hM, hlen, haw, rfl⟩

set_option hygiene false in
macro "memz" : tactic => `(tactic| (
  rw [mec, ha]
  simp (disch := omega) only [memoryExpansionCost.μᵢ', hH.stack, M_pos, toNat_ofNat_small, List.getElem!_cons_zero,
    List.getElem!_cons_succ, ha, toNat_zero]
  rw [Nat.max_eq_left (by unfold qw; omega), toNat_ofNat_small (by unfold qw; omega), Nat.sub_self]))

theorem C'_cdc (s : EVM.State) : C' s .CALLDATACOPY = 3 + 3 * ((s.stack[2]!.toNat + 31) / 32) := rfl
theorem C'_codecopy (s : EVM.State) : C' s .CODECOPY = 3 + 3 * ((s.stack[2]!.toNat + 31) / 32) := rfl

set_option hygiene false in
macro "fwm" d:term "," L:term "," c:term : tactic => `(tactic| (
  obtain ⟨s', hX, hH', hg', ha'⟩ := fwd (vj := vj) (mc := 0) (c := $c) (a' := qw sl pl) (hH := hH) (hg := hg) (hdec := $d)
    (hw1 := by decide) (hw2 := by decide) (hδ := rfl) (hk := by simp) (ho := by simp <;> decide) (hj := by decide)
    (hji := fun h => by cases h) (hr := by decide) (hW := by decide) (hc := rfl)
    (hmc := by memz)
    (hC := by
      first
        | rfl
        | (first | rw [C'_cdc] | rw [C'_codecopy]
           simp (disch := omega) only [hH.stack, toNat_ofNat_small, List.getElem!_cons_zero,
             List.getElem!_cons_succ]))
    (hsuf := by omega)
    (hstep := fun _ g s' hs => ⟨by exact $L, by eff⟩) (hex := by ex)
  rw [hX]; clear hX hH hg ha s; rename' s' => s, hH' => hH, hg' => hg, ha' => ha))

theorem notIn_20 {vj : Array UInt256} (h20 : UInt256.ofNat 20 ∈ vj) : X.notIn (some (UInt256.ofNat 20)) vj = false := by
  simp only [X.notIn, X.belongs, Bool.not_eq_false']; exact Array.contains_iff_mem.mpr h20

/-- Gas the Quill Verifier uses before its `STATICCALL`. -/
def gasPre (sl pl : ℕ) : ℕ := 98 + cm (qw sl pl) + 3 * ((32 + sl + 31) / 32) + 3 * ((pl + 31) / 32)

/-- Gas the Quill Verifier uses after its `STATICCALL`. -/
def gasPost : ℕ := 52

/-- Starting gas sufficient for an accepted call, where `m` is the precompile's charge. -/
def quillVerifierGas (sl pl m : ℕ) : ℕ := gasPre sl pl + 2600 + m + m / 63 + 1 + gasPost

set_option maxHeartbeats 8000000 in
theorem quillVerifier_fwd (sl pl : ℕ) (pfx : ByteArray) (hpl : (bl pfx).length = pl) (hsl : 0 < sl) (hpl0 : 0 < pl)
    (hb : pl + sl + 64 < 2^16)
    (s : EVM.State) (hc : bl s.executionEnv.code = templateList sl pl ++ bl pfx)
    (hpc : s.pc = .ofNat 0) (hstk : s.stack = []) (hmem : bl s.memory = []) (haw : s.activeWords = ⟨0⟩)
    {vj} (h20 : UInt256.ofNat 20 ∈ vj) (k : ℕ) (hγ : 42 ≤ s.gasAvailable.toNat)
    (hok : entryOk s.executionEnv ≠ ⟨0⟩ → s.executionEnv.depth < 1024 ∧
      quillVerifierGas sl pl (mldsaGas (precompileInput s.executionEnv sl pfx)) ≤ s.gasAvailable.toNat) :
    if entryOk s.executionEnv = ⟨0⟩ then ∃ g, X (k + 54) vj s = .ok (.revert g .empty)
    else ∃ s', X (k + 54) vj s = .ok (.success s' s'.H_return) ∧
      s'.returnData = mldsaOut (precompileInput s.executionEnv sl pfx) := by
  generalize hI : s.executionEnv = I at hc hok ⊢
  generalize hγ0 : s.gasAvailable.toNat = γ at hγ hok
  have hH : Holds I s 0 [] (fun _ => 0) s.returnData :=
    ⟨hI, hpc, hstk, fun i => by simp [hmem, pv], by simp [hmem], by simp [hmem, haw, toNat_zero], rfl⟩
  have hg : s.gasAvailable.toNat + 0 = γ := hγ0
  have ha : s.activeWords.toNat = 0 := by rw [haw]; rfl
  generalize s.returnData = rd at hH
  clear hpc hstk hmem haw hI hγ0
  fw d0 hc, op_push (by decide), 0, 3
  fw d5 hc, op_push0, 0, 2
  fw d6 hc, op_calldataload, 0, 3
  fw d7 hc, op_push (by decide), 0, 3
  fw d9 hc, op_shr, 0, 3
  fw d10 hc, op_eq, 0, 3
  fw d11 hc, op_callvalue, 0, 2
  fw d12 hc, op_iszero, 0, 3
  fw d13 hc, op_and, 0, 3
  fw d14 hc, op_push (by decide), 0, 3
  obtain ⟨s', hX, hH', hg', ha'⟩ := fwd (vj := vj) (mc := 0) (c := 10) (hH := hH) (hg := hg) (hdec := d16 hc)
    (hw1 := by decide) (hw2 := by decide) (hδ := rfl) (hk := by simp) (ho := by simp <;> decide) (hj := by decide)
    (hji := fun _ => notIn_20 h20) (hr := by decide) (hW := by decide) (hc := rfl)
    (hmc := by rw [mec]; exact Nat.sub_self _) (hC := rfl) (hsuf := by omega)
    (hstep := fun _ g s' hs => ⟨op_jumpi rfl hH hs, by eff⟩) (hex := by ex)
  rw [hX]; clear hX hH hg ha s; rename' s' => s, hH' => hH, hg' => hg, ha' => ha
  change Holds I s (if entryOk I ≠ ⟨0⟩ then 20 else 16 + 1) _ _ _ at hH
  by_cases he : entryOk I = ⟨0⟩
  · rw [if_pos he]
    rw [if_neg (not_not.mpr he)] at hH
    fw d17 hc, op_push0, 0, 2
    fw d18 hc, op_push0, 0, 2
    obtain ⟨s, hX, hR⟩ := fwd_fin (vj := vj) (mc := 0) (c := 0) (hH := hH) (hg := hg) (hdec := d19 hc)
      (hw := by decide) (hδ := rfl) (hk := by simp) (ho := by simp <;> decide) (hj := by decide)
      (hji := fun h => by cases h) (hr := by decide) (hW := by decide) (hc := rfl)
      (hmc := by simp [memoryExpansionCost, memoryExpansionCost.μᵢ', hH.stack, MachineState.M, toNat_zero, Cₘ, ha])
      (hC := rfl) (hsuf := by omega)
      (hstep := fun _ g s' hs => op_revert hH (by decide) hs) (hex := by ex)
    rw [hX]
    refine ⟨s.gasAvailable, ?_⟩
    rw [if_pos (show (Operation.REVERT == Operation.REVERT) = true from rfl)]
    congr
    exact ba_ext (by rw [hR]; rfl)
  rw [if_neg he]
  rw [if_pos he] at hH
  obtain ⟨hd, hG⟩ := hok he
  unfold quillVerifierGas gasPre gasPost at hG
  fw d20 hc, op_jumpdest, 0, 1
  fw d21 hc, op_push (by decide), 0, 3
  fw d23 hc, op_calldataload, 0, 3
  fw (d24 hc hb), op_push (by decide), 0, 3
  obtain ⟨s', hX, hH', hg', ha'⟩ := fwd (vj := vj) (mc := cm (qw sl pl)) (c := 3) (a' := qw sl pl) (hH := hH)
    (hg := hg) (hdec := d27 hc)
    (hw1 := by decide) (hw2 := by decide) (hδ := rfl) (hk := by simp) (ho := by simp <;> decide) (hj := by decide)
    (hji := fun h => by cases h) (hr := by decide) (hW := by decide) (hc := rfl)
    (hmc := by
      rw [mec, ha]
      simp (disch := omega) only [memoryExpansionCost.μᵢ', hH.stack, M_pos, toNat_ofNat_small,
        List.getElem!_cons_zero, ha]
      rw [show max 0 ((pl + (32 + sl) + 32 + 31) / 32) = qw sl pl by unfold qw; omega]
      simp [cm])
    (hC := rfl) (hsuf := by omega)
    (hstep := fun _ g s' hs => ⟨op_mstore hH (by bnd) hs, by eff⟩) (hex := by ex)
  rw [hX]; clear hX hH hg ha s; rename' s' => s, hH' => hH, hg' => hg, ha' => ha
  fw (d28 hc hb), op_push (by decide), 0, 3
  fw d31 hc, op_push (by decide), 0, 3
  fw d33 hc, op_calldataload, 0, 3
  fw d34 hc, op_push (by decide), 0, 3
  fw d36 hc, op_add, 0, 3
  fw (d37 hc hb), op_push (by decide), 0, 3
  fwm d40 hc, op_calldatacopy hH (by bnd) (by bnd) hs, 3 + 3 * ((32 + sl + 31) / 32)
  fw (d41 hc hb), op_push (by decide), 0, 3
  fw d44 hc, op_push (by decide), 0, 3
  fw d46 hc, op_push0, 0, 2
  fwm d47 hc, op_codecopy hH (by bnd) (by bnd) hs, 3 + 3 * ((pl + 31) / 32)
  fw d48 hc, op_push (by decide), 0, 3
  fw d50 hc, op_push0, 0, 2
  fw (d51 hc hb), op_push (by decide), 0, 3
  fw d54 hc, op_push0, 0, 2
  fw d55 hc, op_push (by decide), 0, 3
  fw d76 hc, op_gas', 0, 2
  obtain ⟨s', hX, ⟨M', hH', -⟩, ⟨ca, hca, hg'⟩, ha'⟩ := fwd_call (vj := vj) (d := precompileInput I sl pfx)
    hH hg (d77 hc) (by decide) (by bnd) (by bnd) (by simp)
    (by
      rw [mec, ha]
      simp (disch := omega) only [memoryExpansionCost.μᵢ', hH.stack, M_pos, toNat_ofNat_small,
        List.getElem!_cons_zero, List.getElem!_cons_succ, ha, toNat_zero]
      rw [Nat.max_eq_left (by unfold qw; omega), Nat.max_eq_left (by unfold qw; omega),
        toNat_ofNat_small (by unfold qw; omega), Nat.sub_self])
    hd
    (by
      simp (disch := omega) only [toNat_zero, toNat_ofNat_small]
      rw [hc, input_eq _ _ _ _ _ _ _ (by rfl) hpl (length_toByteArray _)]
      rfl)
    (by omega)
  have ha'' : s'.activeWords.toNat = qw sl pl := by
    rw [ha', ha]
    simp (disch := omega) only [M_pos, toNat_ofNat_small]
    rw [Nat.max_eq_left (by unfold qw; omega), Nat.max_eq_left (by unfold qw; omega)]
    exact toNat_ofNat_small (by unfold qw; omega)
  rw [hX]; clear hX hH hg ha ha' s; rename' s' => s, hH' => hH, hg' => hg, ha'' => ha
  fw d78 hc, op_push (by decide), 0, 3
  fw d80 hc, op_push0, 0, 2
  fwm d81 hc, op_mload hH (by bnd) hs, 3
  fw d82 hc, op_eq, 0, 3
  fw d83 hc, op_push (by decide), 0, 3
  fw d85 hc, op_returndatasize, 0, 2
  fw d86 hc, op_eq, 0, 3
  fw d87 hc, op_and, 0, 3
  fw d88 hc, op_dup2, 0, 3
  fw d89 hc, op_and, 0, 3
  fw d90 hc, op_push (by decide), 0, 3
  fw d95 hc, op_push (by decide), 0, 3
  fw d97 hc, op_shl, 0, 3
  fw d98 hc, op_mul, 0, 5
  fw d99 hc, op_push0, 0, 2
  fwm d100 hc, op_mstore hH (by bnd) hs, 3
  fw d101 hc, op_push (by decide), 0, 3
  fw d103 hc, op_push0, 0, 2
  obtain ⟨s, hX, -, hrd⟩ := fwd_fin (vj := vj) (mc := 0) (c := 0) (hH := hH) (hg := hg) (hdec := d104 hc)
    (hw := by decide) (hδ := rfl) (hk := by simp) (ho := by simp <;> decide) (hj := by decide)
    (hji := fun h => by cases h) (hr := by decide) (hW := by decide) (hc := rfl) (hmc := by memz)
    (hC := rfl) (hsuf := by omega)
    (hstep := fun _ g s' hs => op_return hH (by bnd) hs) (hex := by ex)
  rw [hX]
  exact ⟨s, by rw [if_neg (show (Operation.RETURN == Operation.REVERT) ≠ true from by decide)], hrd⟩

theorem mldsaOut_ne_empty (d : ByteArray) : mldsaOut d ≠ .empty ↔ mldsaVerify d = true := by
  unfold mldsaOut
  split
  · rename_i h
    refine ⟨fun _ => h, fun _ he => ?_⟩
    have := length_toByteArray (UInt256.ofNat 1)
    rw [he] at this; simp at this
  · rename_i h
    simp [h]

/-- The Quill Verifier's complete behaviour, with `I` its execution environment, `g` its starting gas, `d` its call
depth and `input` the precompile input built from the calldata. Execution with at least 54 steps of fuel:
1. if it completes, it reverts with empty data iff the call is not accepted, and otherwise succeeds and
   returns `magic` only if `mldsaVerify input` (no false positives);
2. completes and reverts with empty data if the call is not accepted and `42 ≤ g`;
3. completes and returns `magic` iff `mldsaVerify input`, otherwise the zero word, if the call is accepted,
   `d < 1024` and `quillVerifierGas sl pl (mldsaGas input) ≤ g` (no false negatives except for depth or gas). -/
theorem quillVerifier_spec (sl pl : ℕ) (pfx : ByteArray) (hpl : (bl pfx).length = pl) (hsl : 0 < sl) (hpl0 : 0 < pl)
    (hb : pl + sl + 64 < 2^16)
    (s : EVM.State) (hc : bl s.executionEnv.code = templateList sl pl ++ bl pfx)
    (hpc : s.pc = .ofNat 0) (hstk : s.stack = []) (hmem : bl s.memory = []) (haw : s.activeWords = ⟨0⟩)
    {vj} (h20 : UInt256.ofNat 20 ∈ vj) {f} (hf : 54 ≤ f) :
    (∀ r, X f vj s = .ok r →
      match r with
      | .revert _ o => entryOk s.executionEnv = ⟨0⟩ ∧ o = .empty
      | .success _ o => entryOk s.executionEnv ≠ ⟨0⟩ ∧
          ∃ b : Bool, o = (if b then magic else ⟨0⟩).toByteArray ∧
            (b → mldsaVerify (precompileInput s.executionEnv sl pfx) = true)) ∧
    (entryOk s.executionEnv = ⟨0⟩ → 42 ≤ s.gasAvailable.toNat →
      ∃ g', X f vj s = .ok (.revert g' .empty)) ∧
    (entryOk s.executionEnv ≠ ⟨0⟩ → s.executionEnv.depth < 1024 →
      quillVerifierGas sl pl (mldsaGas (precompileInput s.executionEnv sl pfx)) ≤ s.gasAvailable.toNat →
      ∃ s', X f vj s = .ok (.success s'
        (if mldsaVerify (precompileInput s.executionEnv sl pfx) then magic else ⟨0⟩).toByteArray)) := by
  obtain ⟨k, rfl⟩ : ∃ k, f = k + 54 := ⟨f - 54, by omega⟩
  refine ⟨fun r h => ?_, fun he hg => ?_, fun he hd hG => ?_⟩
  · have := quillVerifier sl pl pfx hpl hsl hpl0 hb s hc hpc hstk hmem haw h
    split at this <;> simp only at this ⊢
    · exact this
    · obtain ⟨he, b, ho, hv, -⟩ := this
      exact ⟨he, b, ho, hv⟩
  · have := quillVerifier_fwd sl pl pfx hpl hsl hpl0 hb s hc hpc hstk hmem haw h20 k hg (fun h => absurd he h)
    rwa [if_pos he] at this
  · have hg : 42 ≤ s.gasAvailable.toNat := by unfold quillVerifierGas gasPre at hG; omega
    have := quillVerifier_fwd sl pl pfx hpl hsl hpl0 hb s hc hpc hstk hmem haw h20 k hg (fun _ => ⟨hd, hG⟩)
    rw [if_neg he] at this
    obtain ⟨s', hX, hrd⟩ := this
    have hq := quillVerifier sl pl pfx hpl hsl hpl0 hb s hc hpc hstk hmem haw hX
    simp only at hq
    obtain ⟨-, b, ho, -, hbr⟩ := hq
    rw [hrd, mldsaOut_ne_empty] at hbr
    refine ⟨s', ?_⟩
    rw [hX, ho]
    cases b <;> cases hV : mldsaVerify (precompileInput s.executionEnv sl pfx) <;> simp_all

end QuillVerifierProof
