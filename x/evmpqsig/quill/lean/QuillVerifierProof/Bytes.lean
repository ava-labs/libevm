import EvmYul.EVM.Semantics

/-!
# `ByteArray` as `List UInt8`

Every `ByteArray` operation used by the Quill Verifier's execution is normalised to
operations on `List UInt8` via `bl`.
-/

namespace QuillVerifierProof

open EvmYul

/-- The bytes of a `ByteArray`, as a list. -/
abbrev bl (b : ByteArray) : List UInt8 := b.data.toList

theorem ba_ext {a b : ByteArray} (h : bl a = bl b) : a = b := by
  cases a; cases b; simp_all [Array.ext_iff, List.ext_get_iff]

@[simp] theorem bl_mk (l : List UInt8) : bl ⟨⟨l⟩⟩ = l := rfl

@[simp] theorem size_eq (b : ByteArray) : b.size = (bl b).length := by
  cases b; simp [ByteArray.size]

@[simp] theorem bl_empty : bl ByteArray.empty = [] := rfl

@[simp] theorem bl_copySlice (src dest : ByteArray) (so d len : ℕ) (ex : Bool) :
    bl (src.copySlice so dest d len ex) =
      (bl dest).take d ++ ((bl src).drop so).take len ++
        (bl dest).drop (d + min len ((bl src).length - so)) := by
  cases src; cases dest
  simp only [ByteArray.copySlice, bl, Array.toList_append, Array.toList_extract,
    List.extract_eq_drop_take, List.drop_zero, Nat.sub_zero, Array.length_toList]
  rw [Nat.add_sub_cancel_left]
  congr 2
  rw [List.take_of_length_le]; simp

@[simp] theorem bl_append (a b : ByteArray) : bl (a ++ b) = bl a ++ bl b := by
  show bl (ByteArray.append a b) = _
  simp only [ByteArray.append, bl_copySlice]
  simp only [size_eq]
  simp only [List.drop_zero, Nat.sub_zero, min_self]
  rw [List.take_of_length_le (le_refl _), List.take_of_length_le (le_refl _),
    List.drop_of_length_le (by omega), List.append_nil]

@[simp] theorem bl_extract (a : ByteArray) (b e : ℕ) :
    bl (a.extract b e) = ((bl a).drop b).take (e - b) := by
  simp [ByteArray.extract]

@[simp] theorem bl_zeroes (n : USize) : bl (ffi.ByteArray.zeroes n) = List.replicate n.toNat 0 := by
  simp [ffi.ByteArray.zeroes, bl]

theorem get?_eq (b : ByteArray) (n : ℕ) : b.get? n = (bl b)[n]? := by
  unfold ByteArray.get?
  split
  · cases b; simp_all [ByteArray.get]
  · cases b; simp_all


/-- `USize` arguments to `ffi.ByteArray.zeroes` are computed with `BitVec` subtraction. -/
theorem usize_sub (n k : ℕ) (hk : k ≤ n) (h : n < 2^32) :
    ({ toBitVec := (n : BitVec System.Platform.numBits) - (k : BitVec System.Platform.numBits) } : USize).toNat
      = n - k := by
  have hw : 2^32 ≤ 2^System.Platform.numBits := by
    rcases System.Platform.numBits_eq with h' | h' <;> rw [h'] <;> omega
  simp [USize.toNat, BitVec.toNat_sub]
  generalize 2 ^ System.Platform.numBits = W at hw ⊢
  rw [Nat.mod_eq_of_lt (a := k) (by omega), show W - k + n = (n - k) + W by omega, Nat.add_mod_right,
    Nat.mod_eq_of_lt (by omega)]

/-- The byte at `i`, with zero padding beyond the end, as for EVM memory and calldata. -/
def pv (l : List UInt8) (i : ℕ) : UInt8 := (l[i]?).getD 0

/-- `n` bytes from `a`, with zero padding beyond the end. -/
def slice (l : List UInt8) (a n : ℕ) : List UInt8 := (List.range n).map fun k => pv l (a + k)

@[simp] theorem length_slice (l : List UInt8) (a n : ℕ) : (slice l a n).length = n := by
  simp [slice]

theorem pv_of_ge {l : List UInt8} {i : ℕ} (h : l.length ≤ i) : pv l i = 0 := by
  simp [pv, List.getElem?_eq_none h]

theorem take_drop_pad (l : List UInt8) (a n : ℕ) :
    (l.drop a).take n ++ List.replicate (n - ((l.drop a).take n).length) 0 = slice l a n := by
  apply List.ext_getElem
  · simp
  · intro i h1 h2
    simp only [length_slice] at h2
    simp only [slice, List.getElem_map, List.getElem_range, pv]
    by_cases hi : i < ((l.drop a).take n).length
    · rw [List.getElem_append_left hi]
      simp only [List.getElem_take, List.getElem_drop]
      simp at hi
      rw [List.getElem?_eq_getElem (by omega)]; rfl
    · rw [List.getElem_append_right (by omega)]
      simp at hi
      simp only [List.getElem_replicate]
      rw [List.getElem?_eq_none (by omega)]; rfl

theorem bl_readWithPadding (src : ByteArray) (a n : ℕ) (hn : n < 2^32) :
    bl (src.readWithPadding a n) = slice (bl src) a n := by
  unfold ByteArray.readWithPadding ByteArray.readWithoutPadding
  rw [if_neg (by omega)]
  dsimp only
  split
  · rename_i h
    simp only [bl_append, bl_empty, bl_zeroes, List.nil_append, size_eq, List.length_nil]
    rw [usize_sub _ _ (Nat.zero_le _) hn]
    apply List.ext_getElem
    · simp
    · intro i _ h2
      have : src.data.size ≤ a + i := by simp at h; omega
      simp [slice, pv, Array.getElem?_eq_none this]
  · simp only [bl_append, bl_extract, bl_zeroes, size_eq]
    rw [usize_sub _ _ (by simp) hn]
    rw [← take_drop_pad]
    have : List.take (a + min n (bl src).length - a) (List.drop a (bl src)) = List.take n (List.drop a (bl src)) := by
      rw [Nat.add_sub_cancel_left]
      apply List.ext_getElem
      · simp
      · intro i _ _; simp
    rw [this]
theorem toList_loop (bs : ByteArray) (i : ℕ) (r : List UInt8) :
    ByteArray.toList.loop bs i r = r.reverse ++ bs.data.toList.drop i := by
  induction h : bs.size - i generalizing i r with
  | zero =>
    rw [ByteArray.toList.loop]
    rw [if_neg (by omega)]
    rw [List.drop_of_length_le (by simp [ByteArray.size] at h ⊢; omega)]; simp
  | succ k ih =>
    rw [ByteArray.toList.loop]
    rw [if_pos (by omega)]
    rw [ih (i+1) _ (by omega)]
    simp only [List.reverse_cons, List.append_assoc, List.singleton_append]
    congr 1
    have hi : i < bs.data.toList.length := by simp [ByteArray.size] at h ⊢; omega
    rw [List.drop_eq_getElem_cons hi]
    simp [ByteArray.get!]
    simp at hi
    exact getElem!_pos bs.data i hi

theorem toList_eq (bs : ByteArray) : bs.toList = bs.data.toList := by
  simp [ByteArray.toList, toList_loop]

theorem bl_readBytes (src : ByteArray) (a n : ℕ) (hn : n < 2^32) :
    bl (src.readBytes a n) = slice (bl src) a n := by
  unfold ByteArray.readBytes
  have hr : bl (if a < 2^64 && n < 2^64 then src.copySlice a ByteArray.empty 0 n
      else ⟨⟨(src.toList.drop a).take n⟩⟩) = ((bl src).drop a).take n := by
    split
    · simp
    · simp [toList_eq]
  dsimp only
  rw [bl_append, hr, bl_zeroes, size_eq, hr, usize_sub _ _ (by simp) hn, take_drop_pad]

theorem pv_append (l₁ l₂ : List UInt8) (i : ℕ) :
    pv (l₁ ++ l₂) i = if i < l₁.length then pv l₁ i else pv l₂ (i - l₁.length) := by
  unfold pv
  split
  · rw [List.getElem?_append_left (by omega)]
  · rw [List.getElem?_append_right (by omega)]

theorem pv_take (l : List UInt8) (n i : ℕ) : pv (l.take n) i = if i < n then pv l i else 0 := by
  unfold pv; split <;> simp_all [List.getElem?_take]

theorem pv_drop (l : List UInt8) (n i : ℕ) : pv (l.drop n) i = pv l (n + i) := by
  unfold pv; simp [List.getElem?_drop]

theorem pv_replicate (n i : ℕ) : pv (List.replicate n 0) i = 0 := by
  unfold pv; simp [List.getElem?_replicate]; split <;> rfl

theorem usize_cast (n : ℕ) (h : n < 2^32) :
    ({ toBitVec := (n : BitVec System.Platform.numBits) } : USize).toNat = n := by
  have := usize_sub n 0 (Nat.zero_le _) h
  simpa using this

/-- Closes goals left by unfolding `pv` of list operations. -/
macro "pv_finish" : tactic => `(tactic| first
  | rfl
  | omega
  | (congr 1; omega)
  | (rw [pv_of_ge (by omega)]; done)
  | (rw [pv_of_ge (by omega), pv_of_ge (by omega)]; done)
  | (rw [pv_of_ge (l := _) (by omega)]; done))

/-- Memory after `ByteArray.write`, as used by `CALLDATACOPY`, `CODECOPY`, `MSTORE`, and a call's output. -/
theorem pv_write (src dest : ByteArray) (sa da len i : ℕ) (hl : len < 2^32) (hd : da < 2^32)
    (hds : (bl dest).length < 2^32) :
    pv (bl (src.write sa dest da len)) i =
      if da ≤ i ∧ i < da + len then pv (bl src) (sa + (i - da)) else pv (bl dest) i := by
  unfold ByteArray.write
  split
  · simp_all
  split
  · rename_i _ hsa
    dsimp only
    simp only [bl_copySlice, bl_zeroes, size_eq, usize_cast _ (show min len ((bl dest).length - da) < 2^32 by omega),
      pv_append, pv_take, pv_drop, pv_replicate, List.length_take, List.length_replicate, List.length_drop,
      List.length_append, List.drop_zero, Nat.sub_zero]
    simp only [size_eq] at hsa
    split_ifs <;> pv_finish
  · rename_i _ hsa
    dsimp only
    simp only [bl_copySlice, bl_zeroes, bl_append, size_eq, usize_cast _ (show min (bl dest).length (da + len) - (da + min len ((bl src).length - sa)) < 2^32 by omega),
      usize_cast _ (show da - (bl dest).length < 2^32 by omega),
      pv_append, pv_take, pv_drop, pv_replicate, List.length_take, List.length_replicate, List.length_drop,
      List.length_append, List.drop_zero, Nat.sub_zero]
    simp only [size_eq] at hsa
    split_ifs <;> pv_finish

theorem length_write (src dest : ByteArray) (sa da len : ℕ) (hl : len < 2^32) (hd : da < 2^32)
    (hds : (bl dest).length < 2^32) :
    (bl (src.write sa dest da len)).length ≤ max (bl dest).length (da + len) := by
  unfold ByteArray.write
  split
  · simp
  split
  · dsimp only
    simp only [bl_copySlice, bl_zeroes, size_eq, usize_cast _ (show min len ((bl dest).length - da) < 2^32 by omega),
      List.length_append, List.length_take, List.length_drop, List.length_replicate]
    omega
  · dsimp only
    simp only [bl_copySlice, bl_zeroes, bl_append, size_eq,
      usize_cast _ (show min (bl dest).length (da + len) - (da + min len ((bl src).length - sa)) < 2^32 by omega),
      usize_cast _ (show da - (bl dest).length < 2^32 by omega),
      List.length_append, List.length_take, List.length_drop, List.length_replicate]
    omega

theorem bl_toByteArray_loop (l : List UInt8) (r : ByteArray) :
    bl (List.toByteArray.loop l r) = bl r ++ l := by
  induction l generalizing r with
  | nil => simp [List.toByteArray.loop]
  | cons b l ih => simp [List.toByteArray.loop, ih, bl, ByteArray.push]

@[simp] theorem bl_toByteArray (l : List UInt8) : bl l.toByteArray = l := by
  simp [List.toByteArray, bl_toByteArray_loop, bl_empty]

theorem length_toByteArray (v : UInt256) : (bl v.toByteArray).length = 32 := by
  have hb : (bl (BE v.toNat)).length ≤ 32 := by
    simpa [BE] using toBytesBigEndian_length_le (n := v.toNat) v.val.isLt
  simp only [UInt256.toByteArray, bl_append, bl_zeroes, List.length_append, List.length_replicate, size_eq]
  have := usize_sub 32 (bl (BE v.toNat)).length hb (by norm_num)
  simp only [Nat.cast_ofNat] at this
  omega

end QuillVerifierProof
