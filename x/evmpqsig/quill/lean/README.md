# Lean proof of the Quill Verifier runtime code

A machine-checked proof, against Nethermind's [EVMYulLean](https://github.com/NethermindEth/EVMYulLean) model of the EVM, that the Quill Verifier runtime bytecode behaves as an ERC-1271 verifier tied to its ML-DSA public key.

The proof is of the bytecode itself, not of the SpecOps source: EVMYulLean's interpreter executes the 105-byte template followed by the appended prefix.

## Trust base

If the following hold then the guarantees below hold.

1. The Lean 4 kernel is sound. The theorem uses only Lean's standard axioms (`propext`, `Classical.choice`, `Quot.sound`); `build.sh` checks this.
2. EVMYulLean, at the pinned commit, is a faithful model of the EVM.
3. [`evmyullean.patch`](./evmyullean.patch) faithfully models the ML-DSA precompile (see [Modelling](#modelling)).
4. The template in [`Template.lean`](./QuillVerifierProof/Template.lean) equals the SpecOps output (see [Not proven](#not-proven)).

## Theorem

### Assumptions

Let $\ell_s$ be the signature length and $\ell_p$ the prefix length for the parameter set, and

```math
\mathit{pfx} = v \parallel \mathit{pk} \parallel c \parallel \mathit{context}, \qquad |\mathit{pfx}| = \ell_p,
```

where $c$ is the length of $\mathit{context}$ as a 32-byte word.

1. The executing code is $\mathit{template}(\ell_s, \ell_p) \parallel \mathit{pfx}$, with $0 < \ell_s$, $0 < \ell_p$ and $\ell_p + \ell_s + 64 < 2^{16}$ (true for every parameter set).
2. Execution starts at $pc = 0$ with an empty stack and empty memory, as every call does.
3. Offset 20 is in the set of valid jump destinations. It is the template's only `JUMPDEST` (`0x5b`), and no earlier `PUSH` immediate covers it (`PUSH4` at 0 covers bytes 1–4; `PUSH1` at 7 and 14 cover bytes 8 and 15).
4. EVMYulLean's fuel is at least 54. Fuel is a Lean device to make the interpreter terminate, not part of the EVM.

### Definitions

Let $D$ be the calldata, read with zero padding past its end, $D[i, n]$ the $n$ bytes at offset $i$, and $W(i) = D[i, 32]$ as a big-endian word. Let $V$ be the precompile's verification function and $\mathit{gas}$ its price. Let $g$ be the Quill Verifier's starting gas and $d$ its call depth.

```math
\begin{aligned}
\mathit{selector} &= \texttt{0x1626ba7e} & \mathit{magic} &= \mathit{selector} \ll 224 \\
\mathit{entryOk} &\iff \mathit{callvalue} = 0 \land W(0) \gg 224 = \mathit{selector} \\
\mathit{lenPos} &= 4 + W(36) \pmod{2^{256}} \\
\mathit{input} &= \mathit{pfx} \parallel D[\mathit{lenPos}, 32 + \ell_s] \parallel W(4) \\
w &= \lceil (\ell_p + \ell_s + 64) / 32 \rceil \qquad m = \mathit{gas}(\mathit{input}) \\
G &= 98 + 3w + \lfloor w^2 / 512 \rfloor + 3 \lceil (32 + \ell_s) / 32 \rceil + 3 \lceil \ell_p / 32 \rceil + 2600 + m + \lfloor m / 63 \rfloor + 1 + 52
\end{aligned}
```

$W(4)$ is the `hash` argument of `isValidSignature(bytes32 hash, bytes signature)`, and $\mathit{lenPos}$ is the ABI offset of `signature`'s length word, which its bytes immediately follow. $D[\mathit{lenPos}, 32 + \ell_s]$ is therefore the length word followed by $\ell_s$ bytes of `signature`, as the precompile expects; the precompile rejects input whose signature length isn't $\ell_s$, so the Quill Verifier doesn't check it.

$G$ is the gas the Quill Verifier's own instructions use (memory of $w$ words, the two copies, 2600 for a cold access to the precompile's address, and 98 + 52 for the rest) plus enough to forward $m$ to the precompile under the 63/64 rule.

### Statement (`QuillVerifierProof.quillVerifier_spec`)

1. **If execution completes** (no exceptional halt), exactly one of:
   1. it reverts with empty data, and $\lnot \mathit{entryOk}$;
   2. it returns $o$, $\mathit{entryOk}$ holds, and for some boolean $b$, $o = \mathit{magic}$ if $b$ and 32 zero bytes otherwise, with $b \implies V(\mathit{input})$.
2. **If $\lnot \mathit{entryOk}$ and $g \geq 42$**, it completes and reverts with empty data.
3. **If $\mathit{entryOk}$, $d < 1024$ and $g \geq G$**, it completes and returns $\mathit{magic}$ if $V(\mathit{input})$, and 32 zero bytes otherwise.

## Guarantees

1. **No false positives.** `magic` is returned only if $V$ accepts $\mathit{input}$ (1.2), whatever the gas or depth. $\mathit{input}$ is a function of the code (hence of $\mathit{pk}$ and $\mathit{context}$) and of the calldata only; no other state can influence it.
2. **No false negatives except for depth or gas.** If $\mathit{entryOk}$ and $V(\mathit{input})$, then `magic` is returned whenever $d < 1024$ and $g \geq G$ (3).
3. **Output shape.** Execution that completes returns exactly `magic` or 32 zero bytes, or reverts with empty data (1).
4. **Reverts.** The code reverts only on a wrong selector or non-zero call value (1.1), and then always does given 42 gas (2).

## Modelling

1. $V$ is `opaque`: the proof holds for every function $V$, so it needs no model of ML-DSA. It therefore covers the precompile's rejection of zero public keys, or any other change to $V$.
2. $\mathit{gas}$ is libevm's `RequiredGas` formula: a per-parameter-set base plus a per-32-byte-word charge on the message, with the ML-DSA-44 base for malformed input, including invalid length words. The coefficients are `opaque`, so the proof holds for any values.
3. The precompile is at the placeholder address `0x1111…11` (20 bytes). The real address is set at fork activation; changing it changes only the `PUSH20` immediate.
4. The patch also makes `ffi.ByteArray.zeroes` a definition, splits precompile dispatch out of `Θ` and adds three `UInt256` byte lemmas. Every change is marked `QUILL-PROOF FORK`.

## Not proven

1. **Template = SpecOps output.** The template is parameterised over $\ell_s$ and $\ell_p$ (five `PUSH2` immediates). Planned as a Go test over every parameter set and context length.
2. **Init code.** Only the runtime code is proven.

## Files

| File | Contents |
|---|---|
| [`QuillVerifierProof/Template.lean`](./QuillVerifierProof/Template.lean) | The runtime template as a function of $\ell_s, \ell_p$. |
| [`QuillVerifierProof/Decode.lean`](./QuillVerifierProof/Decode.lean) | One generated lemma per instruction offset: what the interpreter decodes there. |
| [`QuillVerifierProof/Bytes.lean`](./QuillVerifierProof/Bytes.lean) | `ByteArray` as `List UInt8`. |
| [`QuillVerifierProof/Ops.lean`](./QuillVerifierProof/Ops.lean) | The invariant `Holds` and the effect of each instruction on it. |
| [`QuillVerifierProof/Call.lean`](./QuillVerifierProof/Call.lean) | The precompile call (`call_mldsa`, `op_staticcall`). |
| [`QuillVerifierProof/Exec.lean`](./QuillVerifierProof/Exec.lean) | The interpreter loop `X` restated for stepping, including its exceptional-halt checks. |
| [`QuillVerifierProof/Main.lean`](./QuillVerifierProof/Main.lean) | Definitions above, and `quillVerifier`: what a completed execution returns. |
| [`QuillVerifierProof/Gas.lean`](./QuillVerifierProof/Gas.lean) | Gas-checked steps of `X`, including the precompile call (`fwd_call`). |
| [`QuillVerifierProof/Live.lean`](./QuillVerifierProof/Live.lean) | `quillVerifier_fwd`: execution completes given enough gas; `quillVerifier_spec`: the statement above. |
| [`evmyullean.patch`](./evmyullean.patch) | Changes to EVMYulLean. |

## Building

```bash
./build.sh [work-dir]
```

Clones EVMYulLean at the pinned commit into `work-dir` (default `.build`), applies the patch, builds the proof and checks the axioms of `QuillVerifierProof.quillVerifier_spec`. Requires the Lean toolchain named in EVMYulLean's `lean-toolchain`.
