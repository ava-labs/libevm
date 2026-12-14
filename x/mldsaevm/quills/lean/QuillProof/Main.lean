import QuillProof.Call
import QuillProof.Decode

namespace QuillProof

open EvmYul EVM

theorem step_run {I s pc stk M rd f vj r w arg} (hH : Holds I s pc stk M rd)
    (hdec : decode I.code (.ofNat pc) = some (w, arg))
    (hw1 : w ∉ [.RETURN, .REVERT]) (hw2 : w ∉ [.STOP, .SELFDESTRUCT]) (h : X f vj s = .ok r) :
    ∃ f' c g s', EVM.step (f'+1) c (some (w, arg)) { s with gasAvailable := g } = .ok s' ∧
      X (f'+1) vj s' = .ok r := by
  cases f with
  | zero => cases h
  | succ f =>
    have hd : decode s.executionEnv.code s.pc = some (w, arg) := by rw [hH.env, hH.pc]; exact hdec
    obtain ⟨f', c, g, s', rfl, h1, h2⟩ := X_run hd hw1 hw2 h
    exact ⟨f', c, g, s', h1, h2⟩

theorem halt_run {I s pc stk M rd f vj r w arg} (hH : Holds I s pc stk M rd)
    (hdec : decode I.code (.ofNat pc) = some (w, arg))
    (hw : w ∈ [.RETURN, .REVERT]) (h : X f vj s = .ok r) :
    ∃ f' c g s', EVM.step (f'+1) c (some (w, arg)) { s with gasAvailable := g } = .ok s' ∧
      r = if w == .REVERT then .revert s'.gasAvailable s'.H_return else .success s' s'.H_return := by
  cases f with
  | zero => cases h
  | succ f =>
    have hd : decode s.executionEnv.code s.pc = some (w, arg) := by rw [hH.env, hH.pc]; exact hdec
    obtain ⟨f', c, g, s', -, h1, h2⟩ := X_halt hd hw h
    exact ⟨f', c, g, s', h1, h2⟩

def selector : UInt256 := .ofNat 0x1626ba7e

/-- The ERC-1271 magic value, `selector << 224`. -/
def magic : UInt256 := UInt256.shiftLeft selector (.ofNat 224)

theorem toNat_zero : (⟨0⟩ : UInt256).toNat = 0 := rfl

theorem u_ext {a b : UInt256} (h : a.toNat = b.toNat) : a = b := by
  cases a; cases b; simp only [UInt256.toNat] at h; congr; exact Fin.ext h

theorem toNat_land (a b : UInt256) : (UInt256.land a b).toNat = a.toNat &&& b.toNat := by
  obtain ⟨⟨a, ha⟩⟩ := a; obtain ⟨⟨b, hb⟩⟩ := b
  simp only [UInt256.land, Fin.land, UInt256.toNat]
  apply Nat.mod_eq_of_lt
  exact Nat.lt_of_le_of_lt Nat.and_le_left ha

theorem toNat_eq (a b : UInt256) : (UInt256.eq a b).toNat = if a = b then 1 else 0 := by
  unfold UInt256.eq UInt256.fromBool Bool.toUInt256
  by_cases h : a = b <;> simp [h]

theorem mul_toNat_one (a b : UInt256) (hb : b.toNat = 1) : a * b = a := by
  apply u_ext
  obtain ⟨⟨a, ha⟩⟩ := a; obtain ⟨⟨b, hbb⟩⟩ := b
  simp only [UInt256.toNat] at hb ⊢; subst hb
  show (a * 1) % _ = a
  simp [Nat.mod_eq_of_lt ha]

theorem mul_toNat_zero (a b : UInt256) (hb : b.toNat = 0) : a * b = ⟨0⟩ := by
  apply u_ext
  obtain ⟨⟨a, ha⟩⟩ := a; obtain ⟨⟨b, hbb⟩⟩ := b
  simp only [UInt256.toNat] at hb ⊢; subst hb
  show (a * 0) % _ = 0
  simp

/-- The final word is `magic` or zero; if `magic`, the call succeeded and returned 32 bytes. -/
theorem result_word (x m o : UInt256) :
    ∃ b : Bool, magic * UInt256.land x (UInt256.land (UInt256.eq o (.ofNat 32)) (UInt256.eq m (.ofNat 1)))
        = (if b then magic else ⟨0⟩) ∧ (b → x ≠ ⟨0⟩ ∧ o = .ofNat 32) ∧
      (x = ⟨1⟩ → o = .ofNat 32 → m = .ofNat 1 → b) := by
  have h1 := toNat_eq m (.ofNat 1)
  have h2 := toNat_eq o (.ofNat 32)
  have ha1 := toNat_land (UInt256.eq o (.ofNat 32)) (UInt256.eq m (.ofNat 1))
  have ha2 := toNat_land x (UInt256.land (UInt256.eq o (.ofNat 32)) (UInt256.eq m (.ofNat 1)))
  have l1 : (UInt256.land (UInt256.eq o (.ofNat 32)) (UInt256.eq m (.ofNat 1))).toNat ≤ 1 := by
    rw [ha1]; exact Nat.le_trans Nat.and_le_right (by split at h1 <;> omega)
  have l2 : (UInt256.land x (UInt256.land (UInt256.eq o (.ofNat 32)) (UInt256.eq m (.ofNat 1)))).toNat ≤ 1 := by
    rw [ha2]; exact Nat.le_trans Nat.and_le_right l1
  by_cases hz : (UInt256.land x (UInt256.land (UInt256.eq o (.ofNat 32)) (UInt256.eq m (.ofNat 1)))).toNat = 0
  · refine ⟨false, mul_toNat_zero _ _ hz, by simp, ?_⟩
    rintro rfl rfl rfl
    rw [ha2, ha1, h1, h2, if_pos rfl, if_pos rfl] at hz
    exact absurd hz (by decide)
  · refine ⟨true, mul_toNat_one _ _ (by omega), fun _ => ⟨?_, ?_⟩, fun _ _ _ => rfl⟩
    · rintro rfl
      rw [ha2] at hz; exact hz (by simp [toNat_zero])
    · by_contra hne
      rw [ha2, ha1, h2, if_neg hne] at hz; exact hz (by simp)

theorem bl_zero_toByteArray : bl (⟨0⟩ : UInt256).toByteArray = List.replicate 32 0 := by
  have h0 : bl (BE (⟨0⟩ : UInt256).toNat) = [] := by
    simp [BE, toNat_zero, toBytesBigEndian_zero]
  have hl := length_toByteArray (⟨0⟩ : UInt256)
  simp only [UInt256.toByteArray, bl_append, bl_zeroes, size_eq, h0, List.length_nil, List.append_nil,
    List.length_replicate, Nat.add_zero] at hl ⊢
  rw [hl]

theorem fromBytes_one_toByteArray :
    fromBytesBigEndian (bl (UInt256.ofNat 1).toByteArray) = 1 := by
  have h0 : bl (BE (UInt256.ofNat 1).toNat) = [1] := by
    simp [BE, toNat_ofNat_small, toBytesBigEndian_one]
  simp only [UInt256.toByteArray, bl_append, bl_zeroes, h0]
  simp [fromBytesBigEndian, fromBytes', fromBytes_zeros]

theorem out_eq (M : ℕ → UInt8) (v : UInt256) :
    (List.range 32).map (fun k => wmem M (bl v.toByteArray) 0 0 32 k) = bl v.toByteArray := by
  apply List.ext_getElem
  · rw [List.length_map, List.length_range, length_toByteArray]
  intro i h1 h2
  simp only [List.getElem_map, List.getElem_range, wmem]
  rw [if_pos ⟨by omega, by simp at h1; omega⟩]
  simp [pv, List.getElem?_eq_getElem h2]

theorem input_eq (T Pf Cd H : List UInt8) (pl sl p : ℕ) (hT : T.length = 123) (hPf : Pf.length = pl)
    (hH : H.length = 32) :
    (List.range (pl + sl + 32)).map
        (wmem (wmem (wmem (fun _ => 0) H 0 (pl + sl) 32) Cd p pl sl) (T ++ Pf) 123 0 pl)
      = Pf ++ slice Cd p sl ++ H := by
  apply List.ext_getElem
  · simp [hPf, hH]; omega
  intro i h1 h2
  simp only [List.getElem_map, List.getElem_range, wmem]
  by_cases a : i < pl
  · rw [if_pos ⟨by omega, by omega⟩, List.getElem_append_left (by simp; omega),
      List.getElem_append_left (by omega)]
    simp [pv, List.getElem?_append_right, hT, List.getElem?_eq_getElem (show i < Pf.length by omega)]
  rw [if_neg (by omega)]
  by_cases b : i < pl + sl
  · rw [if_pos ⟨by omega, by omega⟩, List.getElem_append_left (by simp; omega),
      List.getElem_append_right (by omega)]
    simp [slice, hPf]
  rw [if_neg (by omega), if_pos ⟨by omega, by simp at h1; omega⟩, List.getElem_append_right (by simp; omega)]
  simp [pv, hPf, List.getElem?_eq_getElem (show i - (pl + sl) < H.length by simp at h1; omega)]

/-- The 32-byte word at offset `a` of `cd`, as `CALLDATALOAD` reads it. -/
def cdWord (cd : ByteArray) (a : ℕ) : UInt256 := uInt256OfByteArray (cd.readBytes a 32)

/-- Non-zero iff the selector matches and no value was sent. -/
def entryOk (I : ExecutionEnv .EVM) : UInt256 :=
  UInt256.land (UInt256.isZero I.weiValue)
    (UInt256.eq (UInt256.shiftRight (cdWord I.calldata 0) (.ofNat 224)) selector)

/-- Offset of the signature's payload in calldata, from its ABI head. -/
def sigPos (I : ExecutionEnv .EVM) : UInt256 := .ofNat 36 + cdWord I.calldata 36

/-- Non-zero iff the ABI length of the signature is `sigLen`. -/
def lenOk (I : ExecutionEnv .EVM) (sigLen : ℕ) : UInt256 :=
  UInt256.eq (cdWord I.calldata (sigPos I - .ofNat 32).toNat) (.ofNat sigLen)

/-- The precompile's input: `inputPrefix ‖ signature ‖ hash`. -/
def precompileInput (I : ExecutionEnv .EVM) (sigLen : ℕ) (pfx : ByteArray) : ByteArray :=
  ⟨⟨bl pfx ++ slice (bl I.calldata) (sigPos I).toNat sigLen ++ bl (cdWord I.calldata 4).toByteArray⟩⟩

set_option hygiene false in
macro "run" d:term : tactic => `(tactic|
  obtain ⟨f, c, g, s, hs, h⟩ := step_run hH $d (by decide) (by decide) h)

macro "bnd" : tactic => `(tactic|
  (simp (disch := omega) only [toNat_ofNat_small, toNat_zero]; omega))

set_option maxHeartbeats 4000000 in
theorem quill (sl pl : ℕ) (pfx : ByteArray) (hpl : (bl pfx).length = pl) (hsl : 0 < sl) (hpl0 : 0 < pl)
    (hb : pl + sl + 32 < 2^16)
    (s : EVM.State) (hc : bl s.executionEnv.code = templateList sl pl ++ bl pfx)
    (hpc : s.pc = .ofNat 0) (hstk : s.stack = []) (hmem : bl s.memory = []) (haw : s.activeWords = ⟨0⟩)
    {f vj r} (h : X f vj s = .ok r) :
    match r with
    | .revert _ _ => entryOk s.executionEnv = ⟨0⟩
    | .success s' o => entryOk s.executionEnv ≠ ⟨0⟩ ∧
        ∃ b : Bool, o = (if b then magic else ⟨0⟩).toByteArray ∧
          (b → lenOk s.executionEnv sl ≠ ⟨0⟩ ∧
            mldsaVerify (precompileInput s.executionEnv sl pfx) = true) ∧
          (lenOk s.executionEnv sl ≠ ⟨0⟩ → (b ↔ s'.returnData ≠ .empty)) := by
  generalize hI : s.executionEnv = I at hc ⊢
  have hH : Holds I s 0 [] (fun _ => 0) s.returnData :=
    ⟨hI, hpc, hstk, fun i => by simp [hmem, pv], by simp [hmem], by simp [hmem, haw, toNat_zero], rfl⟩
  clear hpc hstk hmem haw
  run d0 hc; have hH := op_push (by decide) hH hs
  run d5 hc; have hH := op_push0 hH hs
  run d6 hc; have hH := op_calldataload hH hs
  run d7 hc; have hH := op_push (by decide) hH hs
  run d9 hc; have hH := op_shr hH hs
  run d10 hc; have hH := op_eq hH hs
  run d11 hc; have hH := op_callvalue hH hs
  run d12 hc; have hH := op_iszero hH hs
  run d13 hc; have hH := op_and hH hs
  run d14 hc; have hH := op_push (by decide) hH hs
  run d16 hc; have hH := op_jumpi rfl hH hs
  change Holds I s (if entryOk I ≠ ⟨0⟩ then 20 else 16 + 1) _ _ _ at hH
  by_cases he : entryOk I = ⟨0⟩
  · rw [if_neg (not_not.mpr he)] at hH
    run d17 hc; have hH := op_push0 hH hs
    run d18 hc; have hH := op_push0 hH hs
    obtain ⟨f, c, g, s, hs, rfl⟩ := halt_run hH (d19 hc) (by decide) h
    exact he
  rw [if_pos he] at hH
  run d20 hc; have hH := op_jumpdest hH hs
  run d21 hc; have hH := op_push (by decide) hH hs
  run d23 hc; have hH := op_calldataload hH hs
  run d24 hc; have hH := op_push (by decide) hH hs
  run d26 hc; have hH := op_add hH hs
  run (d27 hc hb); have hH := op_push (by decide) hH hs
  run d30 hc; have hH := op_push (by decide) hH hs
  run d32 hc; have hH := op_dup3 hH hs
  run d33 hc; have hH := op_sub hH hs
  run d34 hc; have hH := op_calldataload hH hs
  run d35 hc; have hH := op_eq hH hs
  run d36 hc; have hH := op_push (by decide) hH hs
  run d38 hc; have hH := op_jumpi rfl hH hs
  change Holds I s (if lenOk I sl ≠ ⟨0⟩ then 43 else 38 + 1) [sigPos I] _ _ at hH
  by_cases hl : lenOk I sl = ⟨0⟩
  · rw [if_neg (not_not.mpr hl)] at hH
    run d39 hc; have hH := op_push (by decide) hH hs
    run d41 hc; have hH := op_push0 hH hs
    obtain ⟨f, c, g, s', hs, rfl⟩ := halt_run hH (d42 hc) (by decide) h
    have ho := (op_return hH (by decide) hs).1
    refine ⟨he, false, ba_ext ?_, by simp, fun h => absurd hl h⟩
    rw [ho]
    simp only [Bool.false_eq_true, if_false, bl_zero_toByteArray]
    rfl
  rw [if_pos hl] at hH
  run d43 hc; have hH := op_jumpdest hH hs
  run d44 hc; have hH := op_push (by decide) hH hs
  run d46 hc; have hH := op_calldataload hH hs
  run (d47 hc hb); have hH := op_push (by decide) hH hs
  run d50 hc; have hH := op_mstore hH (by bnd) hs
  run (d51 hc hb); have hH := op_push (by decide) hH hs
  run d54 hc; have hH := op_dup2 hH hs
  run (d55 hc hb); have hH := op_push (by decide) hH hs
  run d58 hc; have hH := op_calldatacopy hH (by bnd) (by bnd) hs
  run (d59 hc hb); have hH := op_push (by decide) hH hs
  run d62 hc; have hH := op_push (by decide) hH hs
  run d64 hc; have hH := op_push0 hH hs
  run d65 hc; have hH := op_codecopy hH (by bnd) (by bnd) hs
  run d66 hc; have hH := op_push (by decide) hH hs
  run d68 hc; have hH := op_push0 hH hs
  run (d69 hc hb); have hH := op_push (by decide) hH hs
  run d72 hc; have hH := op_push0 hH hs
  run d73 hc; have hH := op_push (by decide) hH hs
  run d94 hc; obtain ⟨gas, hH⟩ := op_gas hH hs
  run d95 hc
  obtain ⟨x, o, M, hH, hx01, hxo, hM⟩ := op_staticcall hH (by decide) rfl rfl rfl (by bnd) (by bnd) hs
  run d96 hc; have hH := op_push (by decide) hH hs
  run d98 hc; have hH := op_push0 hH hs
  run d99 hc; have hH := op_mload hH (by bnd) hs
  run d100 hc; have hH := op_eq hH hs
  run d101 hc; have hH := op_push (by decide) hH hs
  run d103 hc; have hH := op_returndatasize hH hs
  run d104 hc; have hH := op_eq hH hs
  run d105 hc; have hH := op_and hH hs
  run d106 hc; have hH := op_dup2 hH hs
  run d107 hc; have hH := op_and hH hs
  run d108 hc; have hH := op_push (by decide) hH hs
  run d113 hc; have hH := op_push (by decide) hH hs
  run d115 hc; have hH := op_shl hH hs
  run d116 hc; have hH := op_mul hH hs
  run d117 hc; have hH := op_push0 hH hs
  run d118 hc; have hH := op_mstore hH (by bnd) hs
  run d119 hc; have hH := op_push (by decide) hH hs
  run d121 hc; have hH := op_push0 hH hs
  obtain ⟨f, c, g, s', hs, rfl⟩ := halt_run hH (d122 hc) (by decide) h
  obtain ⟨ho, hrd⟩ := op_return hH (by bnd) hs
  simp (disch := omega) only [toNat_zero, toNat_ofNat_small, Nat.zero_add] at ho hxo
  rw [out_eq] at ho
  rw [hc, input_eq _ _ _ _ _ _ _ (by rfl) hpl (length_toByteArray _)] at hxo
  change o = (if x = ⟨0⟩ then .empty else mldsaOut (precompileInput I sl pfx)) at hxo
  obtain ⟨b, hw, hb', hb''⟩ := result_word x
    (.ofNat (fromBytesBigEndian ((List.range 32).map fun k => M (UInt256.toNat ⟨0⟩ + k))))
    (UInt256.ofNat o.size)
  refine ⟨he, b, ba_ext (ho.trans (congrArg (fun v => bl v.toByteArray) hw)), fun hb1 => ⟨hl, ?_⟩, fun _ => ?_⟩
  · obtain ⟨hx0, hos⟩ := hb' hb1
    rw [if_neg hx0] at hxo
    unfold mldsaOut at hxo
    split at hxo
    · assumption
    · subst hxo
      exact absurd hos (by decide)
  · rw [hrd]
    constructor
    · intro hb1 he0
      obtain ⟨-, hos⟩ := hb' hb1
      rw [he0] at hos
      exact absurd hos (by decide)
    · intro hne
      rcases hx01 with hx0 | hx1
      · rw [if_pos hx0] at hxo; exact absurd hxo hne
      · have hx0 : x ≠ ⟨0⟩ := by rw [hx1]; decide
        rw [if_neg hx0] at hxo
        unfold mldsaOut at hxo
        split at hxo
        · have hol : (bl o).length = 32 := by rw [hxo]; exact length_toByteArray _
          have hmo : (List.range 32).map (fun k => M (UInt256.toNat ⟨0⟩ + k)) = bl o := by
            apply List.ext_getElem (by simp [hol])
            intro i h1 h2
            simp only [List.getElem_map, List.getElem_range, hM, wmem, toNat_zero, Nat.zero_add]
            rw [if_pos ⟨Nat.zero_le _, by omega⟩]
            simp [pv, List.getElem?_eq_getElem h2]
          apply hb'' hx1
          · rw [size_eq, hol]
          · rw [hmo, hxo, fromBytes_one_toByteArray]
        · exact absurd hxo hne
